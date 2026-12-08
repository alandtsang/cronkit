package cronkit

import (
	"errors"
	"time"

	"github.com/robfig/cron/v3"
)

func parse(d JobDefinition) (cron.Schedule, error) {
	if d.Name == "" || d.Handler == nil || d.Timeout < 0 {
		return nil, errors.New("cronkit: invalid job definition")
	}
	if d.Concurrency != Forbid && d.Concurrency != Allow && d.Concurrency != Queue {
		return nil, errors.New("cronkit: invalid concurrency policy")
	}
	if err := d.Retry.validate(); err != nil {
		return nil, err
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
