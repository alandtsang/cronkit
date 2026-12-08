package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
)

func TestCrossInstanceConfigAcceptance(t *testing.T) {
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ns := unique(t)
	calls := make(chan struct{}, 4)
	makeManager := func() *cronkit.DurableManager {
		m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 25 * time.Millisecond, ReconcileInterval: 50 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(context.Context) error { calls <- struct{}{}; return nil }}); err != nil {
			t.Fatal(err)
		}
		if err := m.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			c, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if err := m.Shutdown(c); err != nil {
				t.Error(err)
			}
		})
		return m
	}
	a, b := makeManager(), makeManager()
	paused, err := a.Pause(ctx, "job")
	if err != nil || paused.Enabled {
		t.Fatal(paused, err)
	}
	if _, err := b.Trigger(ctx, "job", "paused"); !errors.Is(err, store.ErrJobDisabled) {
		t.Fatal(err)
	}
	resumed, err := b.Resume(ctx, "job")
	if err != nil || !resumed.Enabled || resumed.Version <= paused.Version {
		t.Fatal(resumed, err)
	}
	if _, err := a.UpdateSchedule(ctx, "job", "0 0 2 1 *", "UTC", paused.Version); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	updated, err := a.UpdateSchedule(ctx, "job", "0 0 2 1 *", "UTC", resumed.Version)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.GetJob(ctx, "job")
	if err != nil || got.Version != updated.Version || got.Schedule != updated.Schedule {
		t.Fatal(got, err)
	}
	tr, err := b.Trigger(ctx, "job", "resumed")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-calls:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for {
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns, TriggerID: tr.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) == 1 && p.Items[0].State == store.Succeeded {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(p, ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
}
