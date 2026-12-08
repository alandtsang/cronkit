package cronkit

import (
	"context"
	"errors"
	"fmt"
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
	e := Execution{ID: m.nextID, JobName: j.def.Name, TriggerType: kind, StartedAt: time.Now().UTC()}
	if j.running || len(m.active) >= m.limit {
		e.Status = "skipped"
		e.FinishedAt = time.Now().UTC()
		e.Error = ErrBusy.Error()
		m.store.Record(e)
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
		m.store.Record(e)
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

