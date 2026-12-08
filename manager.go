package cronkit

import (
	"context"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

type job struct {
	def     JobDefinition
	version uint64
	entry   cron.EntryID
	running int
}

type Manager struct {
	mu           sync.Mutex
	cron         *cron.Cron
	jobs         map[string]*job
	store        ExecutionStore
	active       map[uint64]Execution
	cancels      map[uint64]context.CancelFunc
	locking      *LockConfig
	nextID       uint64
	started      bool
	closed       bool
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	done         chan struct{}
	limit        int
	queueLimit   int
	queue        []pendingExecution
	retries      map[uint64]*delayedRetry
	middleware   []Middleware
	events       chan Event
	observerDone chan struct{}
	dropped      uint64
	logger       Logger
}

func New() *Manager { return NewWithStore(NewMemoryStore(1000)) }

// NewWithStore accepts a local execution history provider.
func NewWithStore(store ExecutionStore) *Manager {
	if store == nil {
		store = NewMemoryStore(1000)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		cron:    cron.New(cron.WithLocation(time.UTC)),
		jobs:    make(map[string]*job),
		store:   store,
		active:  make(map[uint64]Execution),
		cancels: make(map[uint64]context.CancelFunc),
		retries: make(map[uint64]*delayedRetry),
		ctx:     ctx, cancel: cancel, done: make(chan struct{}), limit: 32, queueLimit: 1000,
	}
}

// Register declares a local handler. Enabled must be explicitly set to true.
func (m *Manager) Register(d JobDefinition) error {
	s, err := parse(d)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if _, ok := m.jobs[d.Name]; ok {
		return ErrDuplicate
	}
	j := &job{def: d, version: 1}
	m.jobs[d.Name] = j
	m.emitLocked(Event{Type: EventJobRegistered, JobName: d.Name, Version: j.version})
	if d.Enabled {
		m.schedule(j, s)
	}
	return nil
}

func (m *Manager) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if !m.started {
		m.started = true
		m.cron.Start()
	}
	return nil
}

func (m *Manager) info(j *job) JobInfo {
	i := JobInfo{Name: j.def.Name, Schedule: j.def.Schedule, Timezone: j.def.Timezone, Enabled: j.def.Enabled, Version: j.version, Concurrency: j.def.Concurrency}
	if j.def.Enabled {
		i.Next = m.cron.Entry(j.entry).Next
	}
	return i
}

func (m *Manager) GetJob(name string) (JobInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[name]
	if !ok {
		return JobInfo{}, ErrNotFound
	}
	return m.info(j), nil
}

func (m *Manager) ListJobs() []JobInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]JobInfo, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, m.info(j))
	}
	return out
}

func (m *Manager) Pause(name string) error  { return m.setEnabled(name, false) }
func (m *Manager) Resume(name string) error { return m.setEnabled(name, true) }
func (m *Manager) setEnabled(name string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	j, ok := m.jobs[name]
	if !ok {
		return ErrNotFound
	}
	if j.def.Enabled == enabled {
		return nil
	}
	s, err := parse(j.def)
	if err != nil {
		return err
	}
	if j.def.Enabled {
		m.cron.Remove(j.entry)
	}
	j.def.Enabled = enabled
	j.version++
	m.discardStaleLocked(j)
	m.emitLocked(Event{Type: EventJobChanged, JobName: j.def.Name, Version: j.version})
	if enabled {
		m.schedule(j, s)
	}
	return nil
}

func (m *Manager) UpdateSchedule(name, spec, timezone string, expectedVersion uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	j, ok := m.jobs[name]
	if !ok {
		return ErrNotFound
	}
	if j.version != expectedVersion {
		return ErrConflict
	}
	d := j.def
	d.Schedule = spec
	d.Timezone = timezone
	s, err := parse(d)
	if err != nil {
		return err
	}
	if j.def.Enabled {
		m.cron.Remove(j.entry)
	}
	j.def = d
	j.version++
	m.discardStaleLocked(j)
	m.emitLocked(Event{Type: EventJobChanged, JobName: j.def.Name, Version: j.version})
	if d.Enabled {
		m.schedule(j, s)
	}
	return nil
}

// Trigger accepts a manual request without changing the schedule.
func (m *Manager) Trigger(name string) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[name]
	if !ok {
		return 0, ErrNotFound
	}
	return m.triggerLocked(j, "manual")
}

func (m *Manager) ListExecutions() []Execution {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.store.List()
	for _, r := range m.retries {
		out = append(out, r.pending.execution)
	}
	for _, p := range m.queue {
		out = append(out, p.execution)
	}
	for _, e := range m.active {
		out = append(out, e)
	}
	return out
}

// Shutdown stops admission, drains handlers, and cancels their context on deadline.
// A manager is not restartable. A handler ignoring cancellation may outlive Shutdown.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		m.started = false
		for _, p := range m.queue {
			m.finishPendingLocked(p, "cancelled", "manager shutdown")
		}
		m.queue = nil
		for id := range m.retries {
			m.cancelRetryLocked(id, "manager shutdown")
		}
		stopped := m.cron.Stop()
		go func() {
			<-stopped.Done()
			m.wg.Wait()
			m.cancel()
			if m.events != nil {
				close(m.events)
				<-m.observerDone
			}
			close(m.done)
		}()
	}
	m.mu.Unlock()
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		m.cancel()
		return ctx.Err()
	}
}
