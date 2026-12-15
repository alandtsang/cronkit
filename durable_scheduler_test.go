package cronkit

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type scheduleFake struct {
	store.Store
	mu   sync.Mutex
	rows map[string]store.Trigger
}

func (f *scheduleFake) Enqueue(_ context.Context, tr store.Trigger) (store.Trigger, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if old, ok := f.rows[tr.DedupKey]; ok {
		return old, nil
	}
	f.rows[tr.DedupKey] = tr
	return tr, nil
}

func TestDurableSchedulePhase(t *testing.T) {
	j := store.JobConfig{Schedule: "*/5 * * * *", Timezone: "Asia/Shanghai"}
	s, err := parseDurableSchedule(j)
	if err != nil {
		t.Fatal(err)
	}
	a := time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC)
	b := a.Add(time.Minute)
	if !s.Next(a).Equal(s.Next(b)) || !s.Next(a).Equal(a.Add(4*time.Minute)) {
		t.Fatal("inconsistent phase")
	}
	for _, spec := range []string{"@every 5m", "CRON_TZ=Local 0 * * * *", "bad"} {
		if _, err := parseDurableSchedule(store.JobConfig{Schedule: spec}); err == nil {
			t.Fatalf("accepted %q", spec)
		}
	}
}

func TestDurableMisfire(t *testing.T) {
	s, err := parseDurableSchedule(store.JobConfig{Schedule: "* * * * *"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	d := durableSchedule{schedule: s, next: at}
	got, ok := nextDue(&d, at.Add(time.Second), 5*time.Second)
	if !ok || !got.Equal(at) || !d.next.Equal(at.Add(time.Minute)) {
		t.Fatal("incorrect nominal instant")
	}
	if _, ok := nextDue(&d, at.Add(3*time.Minute+time.Second), 5*time.Second); ok || !d.next.Equal(at.Add(4*time.Minute)) {
		t.Fatal("misfire was not skipped")
	}
}

func TestDurableScheduledDedup(t *testing.T) {
	f := &scheduleFake{rows: make(map[string]store.Trigger)}
	j := store.JobConfig{Key: store.JobKey{Namespace: "ns", Name: "job"}, Version: 1}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := &DurableManager{opts: DurableOptions{Store: f}}
			tr, err := m.enqueueScheduled(context.Background(), j, at.In(time.FixedZone("other", 3600)))
			if err != nil || !tr.ScheduledAt.Equal(at) || tr.Type != store.Scheduled {
				t.Errorf("unexpected trigger: %+v, %v", tr, err)
			}
		}()
	}
	wg.Wait()
	if len(f.rows) != 1 {
		t.Fatalf("got %d triggers", len(f.rows))
	}
}

type controlledSchedulerClock struct {
	now   time.Time
	steps chan time.Time
	ready chan struct{}
}

func (c *controlledSchedulerClock) Now() time.Time { return c.now }
func (c *controlledSchedulerClock) Wait(ctx context.Context, _ time.Duration) bool {
	select {
	case c.ready <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	select {
	case c.now = <-c.steps:
		return true
	case <-ctx.Done():
		return false
	}
}

func TestSchedulerClockRollbackLoop(t *testing.T) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	j := store.JobConfig{Key: store.JobKey{Namespace: "ns", Name: "job"}, Version: 1, Schedule: "* * * * *", Enabled: true}
	s, err := parseDurableSchedule(j)
	if err != nil {
		t.Fatal(err)
	}
	f := &scheduleFake{rows: make(map[string]store.Trigger)}
	c := &controlledSchedulerClock{now: at, steps: make(chan time.Time), ready: make(chan struct{})}
	m := &DurableManager{schedulerClock: c, opts: DurableOptions{Store: f, LeaseTTL: time.Minute, ReconcileInterval: 24 * time.Hour, MisfireGrace: 5 * time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer func() { cancel(); m.wg.Wait() }()
	m.wg.Add(1)
	go m.scheduleLoop(ctx, []durableSchedule{{job: j, schedule: s, next: at}}, nil)
	ready := func() {
		t.Helper()
		select {
		case <-c.ready:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	ready()
	for _, step := range []struct {
		at   time.Time
		want int
	}{{at.Add(time.Minute), 2}, {at, 2}, {at.Add(time.Minute), 2}, {at.Add(4 * time.Minute), 2}, {at.Add(5 * time.Minute), 3}} {
		select {
		case c.steps <- step.at:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		ready()
		f.mu.Lock()
		n := len(f.rows)
		f.mu.Unlock()
		if n != step.want {
			t.Fatalf("at %v got %d want %d", step.at, n, step.want)
		}
	}
}
