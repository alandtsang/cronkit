package cronkit

import (
	"context"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func (m *DurableManager) GetJob(ctx context.Context, name string) (store.JobConfig, error) {
	return m.opts.Store.GetJob(ctx, store.JobKey{Namespace: m.opts.Namespace, Name: name})
}

func (m *DurableManager) ListJobs(ctx context.Context) ([]store.JobConfig, error) {
	return m.opts.Store.ListJobs(ctx, m.opts.Namespace)
}

// UpdateJob replaces serializable configuration using optimistic concurrency.
func (m *DurableManager) UpdateJob(ctx context.Context, j store.JobConfig, expected uint64) (store.JobConfig, error) {
	if j.Key.Namespace != m.opts.Namespace || j.Key.Name == "" || expected == 0 || j.Timeout < 0 || (j.Concurrency != store.Allow && j.Concurrency != store.Forbid) {
		return store.JobConfig{}, store.ErrInvalid
	}
	if _, err := parseDurableSchedule(j); err != nil {
		return store.JobConfig{}, store.ErrInvalid
	}
	p := RetryPolicy{MaxAttempts: j.Retry.MaxAttempts, InitialBackoff: j.Retry.InitialBackoff, MaxBackoff: j.Retry.MaxBackoff, Exponential: j.Retry.Exponential, Jitter: j.Retry.Jitter}
	if err := p.validate(); err != nil {
		return store.JobConfig{}, store.ErrInvalid
	}
	return m.opts.Store.UpdateJob(ctx, j, expected)
}

func (m *DurableManager) setEnabled(ctx context.Context, name string, enabled bool) (store.JobConfig, error) {
	j, err := m.GetJob(ctx, name)
	if err != nil {
		return j, err
	}
	if j.Enabled == enabled {
		return j, nil
	}
	j.Enabled = enabled
	return m.UpdateJob(ctx, j, j.Version)
}

func (m *DurableManager) Pause(ctx context.Context, name string) (store.JobConfig, error) {
	return m.setEnabled(ctx, name, false)
}

func (m *DurableManager) Resume(ctx context.Context, name string) (store.JobConfig, error) {
	return m.setEnabled(ctx, name, true)
}

func (m *DurableManager) UpdateSchedule(ctx context.Context, name, schedule, timezone string, expected uint64) (store.JobConfig, error) {
	j, err := m.GetJob(ctx, name)
	if err != nil {
		return j, err
	}
	if j.Version != expected {
		return store.JobConfig{}, store.ErrConflict
	}
	j.Schedule, j.Timezone = schedule, timezone
	return m.UpdateJob(ctx, j, expected)
}

// Preserve the next nominal slot for unchanged schedules; a changed calendar
// or newly enabled job starts from the fresh snapshot.
func reconcileSchedules(old, fresh []durableSchedule) []durableSchedule {
	previous := make(map[store.JobKey]durableSchedule, len(old))
	for _, s := range old {
		previous[s.job.Key] = s
	}
	for i := range fresh {
		s := &fresh[i]
		if p, ok := previous[s.job.Key]; ok && p.job.Schedule == s.job.Schedule && p.job.Timezone == s.job.Timezone {
			s.next = p.next
		}
	}
	return fresh
}

type InstanceInfo struct {
	store.Instance
	Offline bool
}

func (m *DurableManager) ListInstances(ctx context.Context) ([]InstanceInfo, error) {
	rows, err := m.opts.Store.ListInstances(ctx, m.opts.Namespace)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]InstanceInfo, 0, len(rows))
	for _, i := range rows {
		out = append(out, InstanceInfo{Instance: i, Offline: now.Sub(i.HeartbeatAt) >= m.opts.OfflineAfter})
	}
	return out, nil
}

func (m *DurableManager) heartbeatLoop(ctx context.Context, i store.Instance) {
	defer m.wg.Done()
	ticker := time.NewTicker(m.opts.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			op, cancel := context.WithTimeout(ctx, m.opts.LeaseTTL/3)
			start := time.Now()
			err := safeDurableCall(func() error { return m.opts.Store.Heartbeat(op, i) })
			if err == nil {
				m.recordHeartbeat(start)
			}
			cancel()
			if ctx.Err() == nil {
				m.report(err)
			}
		}
	}
}

func (m *DurableManager) markDraining() {
	defer close(m.drainDone)
	i := m.instance
	i.State = store.Draining
	ctx, cancel := context.WithTimeout(context.Background(), m.opts.LeaseTTL/3)
	defer cancel()
	m.drainErr = safeDurableCall(func() error { return m.opts.Store.Heartbeat(ctx, i) })
}
