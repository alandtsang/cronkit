package cronkit

import (
	"context"
	"errors"
	"time"
)

// Middleware wraps the handler only, inside the executor's lease and timeout.
// It must invoke next synchronously at most once and be concurrency-safe.
// The first configured middleware is outermost.
type Middleware func(JobHandler) JobHandler

type executionContextKey struct{}

// ExecutionFromContext returns the immutable execution snapshot for a handler.
func ExecutionFromContext(ctx context.Context) (Execution, bool) {
	e, ok := ctx.Value(executionContextKey{}).(Execution)
	return e, ok
}

func (m *Manager) invoke(ctx context.Context, handler JobHandler, e Execution) error {
	for i := len(m.middleware) - 1; i >= 0; i-- {
		handler = m.middleware[i](handler)
	}
	return handler(context.WithValue(ctx, executionContextKey{}, e))
}

type EventType string

const (
	EventJobRegistered     EventType = "job.registered"
	EventJobChanged        EventType = "job.changed"
	EventExecutionPending  EventType = "execution.pending"
	EventExecutionStarted  EventType = "execution.started"
	EventExecutionFinished EventType = "execution.finished"
)

type Event struct {
	Type      EventType
	Time      time.Time
	JobName   string
	Version   uint64
	Execution Execution
}

// Observer receives best-effort events serially, outside the manager mutex.
// Callbacks must return promptly and must not call Shutdown synchronously.
type Observer interface{ Observe(Event) }
type ObserverFunc func(Event)

func (f ObserverFunc) Observe(e Event) { f(e) }

// Logger receives structured lifecycle events through the same bounded dispatcher.
type Logger interface{ Log(Event) }

func (m *Manager) configureExtensions(o Options) error {
	for _, mw := range o.Middleware {
		if mw == nil {
			return errors.New("cronkit: nil middleware")
		}
	}
	for _, ob := range o.Observers {
		if ob == nil {
			return errors.New("cronkit: nil observer")
		}
	}
	m.middleware = append([]Middleware(nil), o.Middleware...)
	m.logger = o.Logger
	if len(o.Observers) == 0 && o.Logger == nil {
		return nil
	}
	observers := append([]Observer(nil), o.Observers...)
	size := o.EventBuffer
	if size == 0 {
		size = 256
	}
	m.events = make(chan Event, size)
	m.observerDone = make(chan struct{})
	go func() {
		defer close(m.observerDone)
		for e := range m.events {
			for _, ob := range observers {
				safeNotify(func() { ob.Observe(e) })
			}
			if m.logger != nil {
				safeNotify(func() { m.logger.Log(e) })
			}
		}
	}()
	return nil
}

func safeNotify(fn func()) {
	defer func() { recover() }()
	fn()
}

// emitLocked is nonblocking. Overflow drops the newest event, not execution state.
func (m *Manager) emitLocked(e Event) {
	if m.events == nil {
		return
	}
	e.Time = time.Now().UTC()
	select {
	case m.events <- e:
	default:
		m.dropped++
	}
}

func (m *Manager) recordLocked(e Execution) {
	m.store.Record(e)
	m.emitLocked(Event{Type: EventExecutionFinished, JobName: e.JobName, Execution: e})
}

// Stats is a consistent local snapshot, independent of observer delivery.
type Stats struct {
	Jobs           int
	EnabledJobs    int
	Running        int
	Pending        int
	DelayedRetries int
	DroppedEvents  uint64
}

func (m *Manager) Stats() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Stats{Jobs: len(m.jobs), Running: len(m.active), Pending: len(m.queue), DelayedRetries: len(m.retries), DroppedEvents: m.dropped}
	for _, j := range m.jobs {
		if j.def.Enabled {
			s.EnabledJobs++
		}
	}
	return s
}
