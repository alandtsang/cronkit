package cronkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/alandtsang/cronkit/locker"
	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

// DurableOptions configures a separate persistent queue consumer.
type DurableOptions struct {
	Store        store.Store
	Locker       locker.Locker
	Namespace    string
	InstanceID   string
	Workers      int
	PollInterval time.Duration
	LeaseTTL     time.Duration
	OnError      func(error)
	// MisfireGrace bounds how late a scheduled instant may be enqueued.
	MisfireGrace      time.Duration
	ReconcileInterval time.Duration
	HeartbeatInterval time.Duration
	OfflineAfter      time.Duration
	RecoveryInterval  time.Duration
	RecoveryBatch     int
}

type DurableManager struct {
	schedulerClock schedulerClock
	observer       *observe.Sink
	mu             sync.Mutex
	opts           DurableOptions
	handlers       map[string]JobHandler
	started        bool
	closed         bool
	cancel         context.CancelFunc
	done           chan struct{}
	wg             sync.WaitGroup
	instance       store.Instance
	drainDone      chan struct{}
	drainErr       error
	heartbeatMu    sync.Mutex
	lastHeartbeat  time.Time
}

func NewDurable(o DurableOptions) (*DurableManager, error) {
	if o.Store == nil || o.Locker == nil || len(o.Namespace) == 0 || len(o.Namespace) > 128 || len(o.InstanceID) == 0 || len(o.InstanceID) > 128 || o.Workers < 0 || o.Workers > 1000 || o.PollInterval < 0 || o.LeaseTTL < 0 || o.MisfireGrace < 0 || o.ReconcileInterval < 0 || o.HeartbeatInterval < 0 || o.OfflineAfter < 0 || o.RecoveryInterval < 0 || o.RecoveryBatch < 0 || o.RecoveryBatch > 1000 {
		return nil, store.ErrInvalid
	}
	if o.RecoveryInterval == 0 {
		o.RecoveryInterval = 5 * time.Second
	}
	if o.RecoveryBatch == 0 {
		o.RecoveryBatch = 100
	}
	if o.Workers == 0 {
		o.Workers = 4
	}
	if o.PollInterval == 0 {
		o.PollInterval = time.Second
	}
	if o.ReconcileInterval == 0 {
		o.ReconcileInterval = 3 * time.Second
	}
	if o.HeartbeatInterval == 0 {
		o.HeartbeatInterval = 10 * time.Second
	}
	if o.OfflineAfter == 0 {
		o.OfflineAfter = 30 * time.Second
	}
	if o.OfflineAfter <= o.HeartbeatInterval {
		return nil, store.ErrInvalid
	}
	if o.MisfireGrace == 0 {
		o.MisfireGrace = 5 * time.Second
	}
	if o.LeaseTTL == 0 {
		o.LeaseTTL = 30 * time.Second
	}
	if o.LeaseTTL < 3*time.Millisecond || o.LeaseTTL%time.Millisecond != 0 {
		return nil, store.ErrInvalid
	}
	return &DurableManager{opts: o, schedulerClock: realSchedulerClock{}, handlers: make(map[string]JobHandler), done: make(chan struct{}), drainDone: make(chan struct{})}, nil
}

// NewDurableObserved enables optional telemetry without changing DurableOptions.
func NewDurableObserved(o DurableOptions, sink *observe.Sink) (*DurableManager, error) {
	m, err := NewDurable(o)
	if err != nil {
		return nil, err
	}
	m.observer = sink
	return m, nil
}

// Register persists defaults without overwriting existing configuration.
// Registration is restricted to the pre-start phase.
func (m *DurableManager) Register(ctx context.Context, d JobDefinition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.closed {
		return store.ErrConflict
	}
	if _, ok := m.handlers[d.Name]; ok {
		return store.ErrConflict
	}
	if d.Handler == nil || d.Name == "" || len(d.Name) > 128 || d.Retry.Retryable != nil {
		return store.ErrInvalid
	}
	if err := d.Retry.validate(); err != nil {
		return err
	}
	policy := store.Forbid
	switch d.Concurrency {
	case Forbid:
	case Allow:
		policy = store.Allow
	default:
		// Distributed Queue requires a separate contention admission policy.
		return store.ErrInvalid
	}
	if _, err := parseDurableSchedule(store.JobConfig{Schedule: d.Schedule, Timezone: d.Timezone}); err != nil {
		return err
	}
	if _, err := m.opts.Store.CreateJob(ctx, store.JobConfig{
		Key: store.JobKey{Namespace: m.opts.Namespace, Name: d.Name}, Schedule: d.Schedule, Timezone: d.Timezone, Enabled: d.Enabled, Timeout: d.Timeout, Concurrency: policy,
		Retry: store.RetryConfig{MaxAttempts: d.Retry.MaxAttempts, InitialBackoff: d.Retry.InitialBackoff, MaxBackoff: d.Retry.MaxBackoff, Exponential: d.Retry.Exponential, Jitter: d.Retry.Jitter},
	}); err != nil {
		return err
	}
	m.handlers[d.Name] = d.Handler
	return nil
}

func durableID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Trigger enqueues a manual request. Reuse requestID after an ambiguous error.
func (m *DurableManager) Trigger(ctx context.Context, name, requestID string) (store.Trigger, error) {
	key := store.JobKey{Namespace: m.opts.Namespace, Name: name}
	dedup, err := store.ManualDedupKey(key, requestID)
	if err != nil {
		return store.Trigger{}, err
	}
	j, err := m.opts.Store.GetJob(ctx, key)
	if err != nil {
		return store.Trigger{}, err
	}
	id, err := durableID()
	if err != nil {
		return store.Trigger{}, err
	}
	return m.opts.Store.Enqueue(ctx, store.Trigger{ID: id, Job: key, Type: store.Manual, DedupKey: dedup, ConfigVersion: j.Version})
}

// Start registers the process identity and starts bounded queue consumers.
// The supplied context bounds startup, not the manager lifetime.
func (m *DurableManager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.closed {
		return store.ErrConflict
	}
	names := make([]string, 0, len(m.handlers))
	for name := range m.handlers {
		names = append(names, name)
	}
	schedules, err := m.loadSchedules(ctx, names, m.schedulerClock.Now())
	if err != nil {
		return err
	}
	m.instance = store.Instance{Namespace: m.opts.Namespace, ID: m.opts.InstanceID, State: store.Online, Jobs: names}
	registeredAt := time.Now()
	if err := m.opts.Store.RegisterInstance(ctx, m.instance); err != nil {
		return err
	}
	m.recordHeartbeat(registeredAt)
	run, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.started = true
	m.wg.Add(1)
	go m.scheduleLoop(run, schedules, names)
	m.wg.Add(1)
	go m.heartbeatLoop(run, m.instance)
	m.wg.Add(1)
	go m.recoveryLoop(run)
	for i := 0; i < m.opts.Workers; i++ {
		m.wg.Add(1)
		go m.worker(run, names)
	}
	go func() {
		m.wg.Wait()
		close(m.done)
	}()
	return nil
}

func (m *DurableManager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if !m.started {
		m.closed = true
		m.mu.Unlock()
		return nil
	}
	if !m.closed {
		m.closed = true
		m.cancel()
		go m.markDraining()
	}
	m.mu.Unlock()
	select {
	case <-m.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-m.drainDone:
		return m.drainErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *DurableManager) report(err error) {
	if err == nil || m.opts.OnError == nil {
		return
	}
	defer func() { recover() }()
	m.opts.OnError(err)
}

func (m *DurableManager) worker(ctx context.Context, names []string) {
	defer m.wg.Done()
	for ctx.Err() == nil {
		var c store.Claim
		err := store.ErrNoWork
		start := time.Now()
		if m.heartbeatFresh(start) {
			op, cancel := context.WithTimeout(ctx, m.opts.LeaseTTL/3)
			err = safeDurableCall(func() error {
				var claimErr error
				c, claimErr = m.opts.Store.Claim(op, store.ClaimRequest{Namespace: m.opts.Namespace, InstanceID: m.opts.InstanceID, Jobs: names, TTL: m.opts.LeaseTTL})
				return claimErr
			})
			cancel()
			if m.observer != nil {
				m.observer.Record("worker_claim", start, observe.Classify(err))
			}
		}
		if err == nil {
			if ctx.Err() != nil || time.Since(start) >= m.opts.LeaseTTL/3 || !m.heartbeatFresh(time.Now()) {
				m.report(store.ErrClaimLost)
			} else {
				m.executeClaim(ctx, c)
			}
			continue
		}
		if !errors.Is(err, store.ErrNoWork) && ctx.Err() == nil {
			m.report(err)
		}
		timer := time.NewTimer(m.opts.PollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
