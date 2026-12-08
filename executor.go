package cronkit

import (
	"context"
	"errors"
	"fmt"
	"github.com/alandtsang/cronkit/locker"
	"time"
)

func (m *Manager) triggerLocked(j *job, kind string) (uint64, error) {
	if m.closed || !m.started {
		return 0, ErrNotRunning
	}
	if !j.def.Enabled {
		return 0, ErrPaused
	}
	m.nextID++
	e := Execution{ID: m.nextID, TriggerID: m.nextID, Attempt: 1, JobName: j.def.Name, TriggerType: kind, QueuedAt: time.Now().UTC()}
	return e.ID, m.admitLocked(j, e)
}

func (m *Manager) admitLocked(j *job, e Execution) error {
	if (j.def.Concurrency != Allow && j.running > 0) || len(m.active) >= m.limit {
		if j.def.Concurrency == Queue && len(m.queue)+len(m.retries) < m.queueLimit {
			e.Status = "pending"
			m.queue = append(m.queue, pendingExecution{job: j, version: j.version, execution: e})
			m.emitLocked(Event{Type: EventExecutionPending, JobName: e.JobName, Execution: e})
			return nil
		}
		e.Status = "skipped"
		e.FinishedAt = time.Now().UTC()
		e.Error = ErrBusy.Error()
		m.recordLocked(e)
		return ErrBusy
	}
	m.launchLocked(j, e)
	return nil
}

func (m *Manager) launchLocked(j *job, e Execution) {
	e.Status = "running"
	e.StartedAt = time.Now().UTC()
	m.active[e.ID] = e
	m.emitLocked(Event{Type: EventExecutionStarted, JobName: e.JobName, Execution: e})
	j.running++
	d := j.def
	m.wg.Add(1)
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancels[e.ID] = cancel
	go m.execute(ctx, cancel, j, d, j.version, e)
}

func (m *Manager) execute(ctx context.Context, cancel context.CancelFunc, j *job, d JobDefinition, version uint64, e Execution) {
	defer m.wg.Done()
	defer cancel()
	completed := false
	retryable := false
	if d.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d.Timeout)
		defer cancel()
	}
	defer func() {
		if p := recover(); p != nil || !completed {
			retryable = false
			if e.Status != "lost" {
				e.Status = "failed"
			}
			if p != nil {
				e.Error = fmt.Sprint(p)
			} else {
				e.Error = "handler did not return normally"
			}
		}
		e.FinishedAt = time.Now().UTC()
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.active, e.ID)
		delete(m.cancels, e.ID)
		j.running--
		m.recordLocked(e)
		m.dispatchLocked()
		if retryable && e.Status == "failed" && ctx.Err() == nil && !m.closed && j.version == version && j.def.Enabled {
			m.scheduleRetryLocked(j, e, d.Retry)
		}
	}()
	if m.locking != nil && d.Concurrency != Allow {
		lease, err := m.acquireLease(ctx, d.Name)
		if err != nil {
			e.Status = "failed"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				e.Status = "timeout"
			} else if ctx.Err() != nil {
				e.Status = "cancelled"
			} else if errors.Is(err, locker.ErrHeld) {
				e.Status = "skipped"
			}
			e.Error = err.Error()
			completed = true
			return
		}
		stop, lost := maintainLease(lease, m.locking.TTL, cancel)
		defer func() {
			stop()
			if err := <-lost; err != nil {
				e.Status = "lost"
				e.Error = err.Error()
			}
			rctx, rcancel := context.WithTimeout(context.Background(), m.locking.TTL/3)
			defer rcancel()
			if err := releaseLease(rctx, lease); err != nil {
				e.Status = "lost"
				e.Error = err.Error()
			}
		}()
	}
	var err error
	if ctx.Err() != nil {
		err = ctx.Err()
	} else {
		err = m.invoke(ctx, d.Handler, e)
	}
	completed = true
	if err != nil && ctx.Err() == nil && d.Retry.MaxAttempts > e.Attempt {
		retryable = canRetry(d.Retry, err)
	}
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

// releaseLease treats a provider panic as uncertain ownership.
func releaseLease(ctx context.Context, lease locker.Lease) (err error) {
	returned := false
	defer func() {
		if !returned {
			recover()
			err = locker.ErrLost
		}
	}()
	err = lease.Release(ctx)
	returned = true
	return err
}
