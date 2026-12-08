package cronkit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alandtsang/cronkit/store"
	"github.com/robfig/cron/v3"
)

type durableSchedule struct {
	job      store.JobConfig
	schedule cron.Schedule
	next     time.Time
}

// Use an explicit location so host-local timezone cannot affect deduplication.
// Relative @every schedules have no shared phase across independently started
// instances and are deliberately rejected in durable mode.
func parseDurableSchedule(j store.JobConfig) (cron.Schedule, error) {
	spec := strings.TrimSpace(j.Schedule)
	zone := j.Timezone
	if strings.HasPrefix(spec, "CRON_TZ=") || strings.HasPrefix(spec, "TZ=") {
		parts := strings.Fields(spec)
		if len(parts) < 2 || zone != "" {
			return nil, store.ErrInvalid
		}
		zone = strings.SplitN(parts[0], "=", 2)[1]
		if zone == "" {
			return nil, store.ErrInvalid
		}
		spec = strings.Join(parts[1:], " ")
	}
	if zone == "" {
		zone = "UTC"
	}
	if zone == "Local" || strings.HasPrefix(spec, "@every") {
		return nil, store.ErrInvalid
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return nil, fmt.Errorf("%w: timezone: %v", store.ErrInvalid, err)
	}
	s, err := cron.ParseStandard("CRON_TZ=" + zone + " " + spec)
	if err != nil {
		return nil, fmt.Errorf("%w: schedule: %v", store.ErrInvalid, err)
	}
	return s, nil
}

func (m *DurableManager) loadSchedules(ctx context.Context, names []string, now time.Time) ([]durableSchedule, error) {
	out := make([]durableSchedule, 0, len(names))
	for _, name := range names {
		j, err := m.opts.Store.GetJob(ctx, store.JobKey{Namespace: m.opts.Namespace, Name: name})
		if err != nil {
			return nil, err
		}
		s, err := parseDurableSchedule(j)
		if err != nil {
			return nil, fmt.Errorf("job %q: %w", name, err)
		}
		if j.Enabled {
			out = append(out, durableSchedule{job: j, schedule: s, next: s.Next(now.UTC())})
		}
	}
	return out, nil
}

func (m *DurableManager) enqueueScheduled(ctx context.Context, j store.JobConfig, at time.Time) (store.Trigger, error) {
	at = at.UTC()
	key, err := store.ScheduledDedupKey(j.Key, at)
	if err != nil {
		return store.Trigger{}, err
	}
	id, err := durableID()
	if err != nil {
		return store.Trigger{}, err
	}
	return m.opts.Store.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Scheduled, DedupKey: key, ConfigVersion: j.Version, ScheduledAt: at})
}

// nextDue advances from the nominal instant, skipping older missed slots.
// At most one slot per job is emitted per scheduler pass.
func nextDue(s *durableSchedule, now time.Time, grace time.Duration) (time.Time, bool) {
	at := s.next
	if at.IsZero() || at.After(now) {
		return time.Time{}, false
	}
	if now.Sub(at) > grace {
		s.next = s.schedule.Next(now)
		return time.Time{}, false
	}
	s.next = s.schedule.Next(now)
	return at, true
}

func (m *DurableManager) scheduleLoop(ctx context.Context, schedules []durableSchedule, names []string) {
	defer m.wg.Done()
	nextSync := time.Now().Add(m.opts.ReconcileInterval)
	for ctx.Err() == nil {
		if !time.Now().Before(nextSync) {
			op, cancel := context.WithTimeout(ctx, m.opts.LeaseTTL/3)
			var fresh []durableSchedule
			err := safeDurableCall(func() error {
				var loadErr error
				fresh, loadErr = m.loadSchedules(op, names, time.Now())
				return loadErr
			})
			cancel()
			if err == nil {
				schedules = reconcileSchedules(schedules, fresh)
			} else if ctx.Err() == nil {
				m.report(err)
			}
			nextSync = time.Now().Add(m.opts.ReconcileInterval)
		}
		for i := range schedules {
			if ctx.Err() != nil {
				return
			}
			s := &schedules[i]
			at, ok := nextDue(s, time.Now().UTC(), m.opts.MisfireGrace)
			if !ok {
				continue
			}
			op, cancel := context.WithTimeout(ctx, m.opts.LeaseTTL/3)
			err := safeDurableCall(func() error {
				_, err := m.enqueueScheduled(op, s.job, at)
				return err
			})
			cancel()
			if err != nil && !errors.Is(err, store.ErrJobDisabled) && !errors.Is(err, store.ErrStaleConfig) && ctx.Err() == nil {
				m.report(err)
			}
		}
		wait := time.Until(nextSync)
		if wait > time.Second {
			wait = time.Second
		}
		now := time.Now().UTC()
		for _, s := range schedules {
			if !s.next.IsZero() && s.next.Sub(now) < wait {
				wait = s.next.Sub(now)
			}
		}
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
