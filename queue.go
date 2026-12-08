package cronkit

import (
	"errors"
	"time"
)

// Options configures local execution capacity. Zero values select defaults.
type Options struct {
	MaxWorkers   int
	MaxQueueSize int
	Store        ExecutionStore
	Locking      *LockConfig
	Middleware   []Middleware
	Observers    []Observer
	Logger       Logger
	EventBuffer  int
}

func NewWithOptions(o Options) (*Manager, error) {
	if o.MaxWorkers < 0 || o.MaxQueueSize < 0 || o.EventBuffer < 0 {
		return nil, errors.New("cronkit: invalid capacity")
	}
	var m *Manager
	if o.Locking != nil {
		var err error
		m, err = NewWithLocking(o.Store, *o.Locking)
		if err != nil {
			return nil, err
		}
	} else {
		m = NewWithStore(o.Store)
	}
	if o.MaxWorkers > 0 {
		m.limit = o.MaxWorkers
	}
	if o.MaxQueueSize > 0 {
		m.queueLimit = o.MaxQueueSize
	}
	if err := m.configureExtensions(o); err != nil {
		m.cancel()
		return nil, err
	}
	return m, nil
}

type pendingExecution struct {
	job       *job
	version   uint64
	execution Execution
}

func (m *Manager) removePendingLocked(i int) {
	copy(m.queue[i:], m.queue[i+1:])
	m.queue[len(m.queue)-1] = pendingExecution{}
	m.queue = m.queue[:len(m.queue)-1]
}

func (m *Manager) finishPendingLocked(p pendingExecution, status, reason string) {
	e := p.execution
	e.Status = status
	e.Error = reason
	e.FinishedAt = time.Now().UTC()
	m.recordLocked(e)
}

func (m *Manager) discardStaleLocked(j *job) {
	for id, r := range m.retries {
		if r.pending.job == j && r.pending.version != j.version {
			m.cancelRetryLocked(id, "job configuration changed")
		}
	}
	for i := 0; i < len(m.queue); {
		p := m.queue[i]
		if p.job == j && p.version != j.version {
			m.removePendingLocked(i)
			m.finishPendingLocked(p, "cancelled", "job configuration changed")
		} else {
			i++
		}
	}
}

// Dispatch oldest eligible requests, without blocking unrelated jobs behind
// a busy job. All admission and dispatch occur under the manager mutex.
func (m *Manager) dispatchLocked() {
	if m.closed || !m.started {
		return
	}
	for i := 0; i < len(m.queue) && len(m.active) < m.limit; {
		p := m.queue[i]
		if !p.job.def.Enabled || p.version != p.job.version {
			m.removePendingLocked(i)
			m.finishPendingLocked(p, "cancelled", "job configuration changed")
			continue
		}
		if p.job.running > 0 {
			i++
			continue
		}
		m.removePendingLocked(i)
		m.launchLocked(p.job, p.execution)
	}
}
