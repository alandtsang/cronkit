package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type configFake struct {
	store.Store
	job store.JobConfig
}

func (f *configFake) GetJob(context.Context, store.JobKey) (store.JobConfig, error) {
	return f.job, nil
}

func (f *configFake) UpdateJob(_ context.Context, j store.JobConfig, expected uint64) (store.JobConfig, error) {
	if f.job.Version != expected {
		return store.JobConfig{}, store.ErrConflict
	}
	j.Version = expected + 1
	f.job = j
	return j, nil
}

func TestDurableConfigCAS(t *testing.T) {
	f := &configFake{job: store.JobConfig{Key: store.JobKey{Namespace: "ns", Name: "job"}, Schedule: "* * * * *", Enabled: true, Version: 1, Concurrency: store.Forbid}}
	m := &DurableManager{opts: DurableOptions{Store: f, Namespace: "ns"}}
	ctx := context.Background()
	j, err := m.Pause(ctx, "job")
	if err != nil || j.Enabled || j.Version != 2 {
		t.Fatal(j, err)
	}
	if _, err := m.UpdateSchedule(ctx, "job", "0 * * * *", "UTC", 1); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	j, err = m.Resume(ctx, "job")
	if err != nil || !j.Enabled || j.Version != 3 {
		t.Fatal(j, err)
	}
	if _, err := m.UpdateSchedule(ctx, "job", "@every 5m", "", 3); err == nil {
		t.Fatal("accepted relative schedule")
	}
}

func TestDurableReconcile(t *testing.T) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	j := store.JobConfig{Key: store.JobKey{Namespace: "ns", Name: "job"}, Schedule: "* * * * *", Version: 1}
	old := []durableSchedule{{job: j, next: at}}
	j.Version++
	fresh := []durableSchedule{{job: j, next: at.Add(time.Minute)}}
	got := reconcileSchedules(old, fresh)
	if !got[0].next.Equal(at) || got[0].job.Version != 2 {
		t.Fatal(got)
	}
	j.Schedule = "0 * * * *"
	fresh = []durableSchedule{{job: j, next: at.Add(time.Hour)}}
	if !reconcileSchedules(old, fresh)[0].next.Equal(at.Add(time.Hour)) {
		t.Fatal("changed calendar retained stale slot")
	}
	if len(reconcileSchedules(old, nil)) != 0 {
		t.Fatal("disabled job retained")
	}
}
