package cronkit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

var (
	ErrNotFound   = errors.New("cronkit: job not found")
	ErrDuplicate  = errors.New("cronkit: duplicate job")
	ErrPaused     = errors.New("cronkit: job paused")
	ErrNotRunning = errors.New("cronkit: manager not running")
	ErrConflict   = errors.New("cronkit: config version conflict")
	ErrBusy       = errors.New("cronkit: execution capacity exhausted")
	ErrClosed     = errors.New("cronkit: manager closed")
)

type JobHandler func(context.Context) error

type JobDefinition struct {
	Name     string
	Schedule string
	Timezone string
	Enabled  bool
	Timeout  time.Duration
	Handler  JobHandler
}

type JobInfo struct {
	Name     string
	Schedule string
	Timezone string
	Enabled  bool
	Version  uint64
	Next     time.Time
}

type Execution struct {
	ID          uint64
	JobName     string
	TriggerType string
	Status      string
	StartedAt   time.Time
	FinishedAt  time.Time
	Error       string
}

type job struct {
	def     JobDefinition
	version uint64
	entry   cron.EntryID
	running bool
}

type Manager struct {
	mu      sync.Mutex
	cron    *cron.Cron
	jobs    map[string]*job
	history []Execution
	active  map[uint64]Execution
	nextID  uint64
	started bool
	closed  bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	done    chan struct{}
	limit   int
}

func New() *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		cron:   cron.New(cron.WithLocation(time.UTC)),
		jobs:   make(map[string]*job),
		active: make(map[uint64]Execution),
		ctx:    ctx, cancel: cancel, done: make(chan struct{}), limit: 32,
	}
}

func parse(d JobDefinition) (cron.Schedule, error) {
	if d.Name == "" || d.Handler == nil || d.Timeout < 0 {
		return nil, errors.New("cronkit: invalid job definition")
	}
	spec := d.Schedule
	if d.Timezone != "" {
		if _, err := time.LoadLocation(d.Timezone); err != nil {
			return nil, err
		}
		spec = "CRON_TZ=" + d.Timezone + " " + spec
	}
	return cron.ParseStandard(spec)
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
	if d.Enabled {
		m.schedule(j, s)
	}
	return nil
}

// schedule is called under m.mu. A version guard rejects stale callbacks.
func (m *Manager) schedule(j *job, s cron.Schedule) {
	name, version := j.def.Name, j.version
	j.entry = m.cron.Schedule(s, cron.FuncJob(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		current, ok := m.jobs[name]
		if !ok || current.version != version || !current.def.Enabled {
			return
		}
		_, _ = m.triggerLocked(current, "scheduled")
	}))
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
	i := JobInfo{Name: j.def.Name, Schedule: j.def.Schedule, Timezone: j.def.Timezone, Enabled: j.def.Enabled, Version: j.version}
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

func (m *Manager) record(e Execution) {
	m.history = append(m.history, e)
	if len(m.history) > 1000 {
		copy(m.history, m.history[len(m.history)-1000:])
		m.history = m.history[:1000]
	}
}

func (m *Manager) triggerLocked(j *job, kind string) (uint64, error) {
	if m.closed || !m.started {
		return 0, ErrNotRunning
	}
	if !j.def.Enabled {
		return 0, ErrPaused
	}
	m.nextID++
	e := Execution{ID: m.nextID, JobName: j.def.Name, TriggerType: kind, StartedAt: time.Now().UTC()}
	if j.running || len(m.active) >= m.limit {
		e.Status = "skipped"
		e.FinishedAt = time.Now().UTC()
		e.Error = ErrBusy.Error()
		m.record(e)
		return e.ID, ErrBusy
	}
	e.Status = "running"
	m.active[e.ID] = e
	j.running = true
	d := j.def
	m.wg.Add(1)
	go m.execute(j, d, e)
	return e.ID, nil
}

func (m *Manager) execute(j *job, d JobDefinition, e Execution) {
	defer m.wg.Done()
	ctx := m.ctx
	if d.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d.Timeout)
		defer cancel()
	}
	defer func() {
		if p := recover(); p != nil {
			e.Status = "failed"
			e.Error = fmt.Sprint(p)
		}
		e.FinishedAt = time.Now().UTC()
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.active, e.ID)
		j.running = false
		m.record(e)
	}()
	err := d.Handler(ctx)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		e.Status = "timeout"
	case errors.Is(ctx.Err(), context.Canceled):
		e.Status = "cancelled"
	case err != nil:
		e.Status = "failed"
	default:
		e.Status = "success"
	}
	if err != nil {
		e.Error = err.Error()
	} else if ctx.Err() != nil {
		e.Error = ctx.Err().Error()
	}
}

func (m *Manager) ListExecutions() []Execution {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]Execution(nil), m.history...)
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
		stopped := m.cron.Stop()
		go func() { <-stopped.Done(); m.wg.Wait(); m.cancel(); close(m.done) }()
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
