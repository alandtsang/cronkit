package cronkit

import (
	"errors"
	"math/rand"
	"time"
)

// RetryPolicy is opt-in. MaxAttempts includes the initial execution.
// Only errors returned by the handler are retried, not panics or lease failures.
// Retryable must be concurrency-safe and must not panic.
type RetryPolicy struct {
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	Exponential    bool
	Jitter         float64
	Retryable      func(error) bool
}

func (p RetryPolicy) validate() error {
	if p.MaxAttempts < 0 || p.InitialBackoff < 0 || p.MaxBackoff < 0 || !(p.Jitter >= 0 && p.Jitter <= 1) || (p.MaxBackoff > 0 && p.MaxBackoff < p.InitialBackoff) || (p.MaxAttempts > 1 && p.InitialBackoff <= 0) {
		return errors.New("cronkit: invalid retry policy")
	}
	return nil
}

func (p RetryPolicy) delay(attempt int) time.Duration {
	d := p.InitialBackoff
	capDelay := p.MaxBackoff
	if capDelay == 0 {
		capDelay = time.Duration(1<<63 - 1)
	}
	if p.Exponential {
		for i := 1; i < attempt; i++ {
			if d > capDelay/2 {
				d = capDelay
				break
			}
			d *= 2
		}
	}
	if p.Jitter > 0 {
		// Downward jitter preserves the configured maximum and avoids overflow.
		d -= time.Duration(float64(d) * p.Jitter * rand.Float64())
	}
	return d
}

type delayedRetry struct {
	pending pendingExecution
	timer   *time.Timer
}

func (m *Manager) scheduleRetryLocked(j *job, previous Execution, p RetryPolicy) {
	if previous.Attempt >= p.MaxAttempts {
		return
	}
	m.nextID++
	now := time.Now().UTC()
	delay := p.delay(previous.Attempt)
	e := Execution{ID: m.nextID, TriggerID: previous.TriggerID, Attempt: previous.Attempt + 1, JobName: previous.JobName, TriggerType: "retry", Status: "pending", QueuedAt: now, AvailableAt: now.Add(delay)}
	pending := pendingExecution{job: j, version: j.version, execution: e}
	if len(m.queue)+len(m.retries) >= m.queueLimit {
		m.finishPendingLocked(pending, "skipped", ErrBusy.Error())
		return
	}
	r := &delayedRetry{pending: pending}
	m.retries[e.ID] = r
	m.emitLocked(Event{Type: EventExecutionPending, JobName: e.JobName, Execution: e})
	r.timer = time.AfterFunc(delay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.retries[e.ID] != r {
			return
		}
		delete(m.retries, e.ID)
		if m.closed || !j.def.Enabled || j.version != pending.version {
			m.finishPendingLocked(pending, "cancelled", "job configuration changed or manager closed")
			return
		}
		_ = m.admitLocked(j, e)
	})
}

func (m *Manager) cancelRetryLocked(id uint64, reason string) bool {
	r, ok := m.retries[id]
	if !ok {
		return false
	}
	delete(m.retries, id)
	r.timer.Stop()
	m.finishPendingLocked(r.pending, "cancelled", reason)
	return true
}

func canRetry(p RetryPolicy, err error) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return p.Retryable == nil || p.Retryable(err)
}
