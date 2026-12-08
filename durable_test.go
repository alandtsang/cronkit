package cronkit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker/memory"
	"github.com/alandtsang/cronkit/store"
)

type durableFake struct {
	store.Store
	completed chan store.Completion
}

func (f *durableFake) GetJob(_ context.Context, key store.JobKey) (store.JobConfig, error) {
	return store.JobConfig{Key: key, Enabled: true, Version: 1, Concurrency: store.Allow}, nil
}

func (f *durableFake) Complete(_ context.Context, c store.Completion) error {
	f.completed <- c
	return nil
}

func TestDurableClaim(t *testing.T) {
	f := &durableFake{completed: make(chan store.Completion, 1)}
	m, err := NewDurable(DurableOptions{Store: f, Locker: memory.New(), Namespace: "ns", InstanceID: "worker", LeaseTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	c := store.Claim{Trigger: store.Trigger{ID: "trigger", Job: store.JobKey{Namespace: "ns", Name: "job"}, ConfigVersion: 1, Attempt: 1}, Token: "token"}
	m.handlers["job"] = func(context.Context) error { return nil }
	m.executeClaim(context.Background(), c)
	if got := <-f.completed; got.State != store.Succeeded || got.ClaimToken != "token" {
		t.Fatal(got)
	}
	m.handlers["job"] = func(context.Context) error { panic("boom") }
	m.executeClaim(context.Background(), c)
	if got := <-f.completed; got.State != store.Failed || got.RetryAfter != nil {
		t.Fatal(got)
	}
	m.handlers["job"] = func(context.Context) error { return errors.New("failure") }
	m.executeClaim(context.Background(), c)
	if got := <-f.completed; got.State != store.Failed {
		t.Fatal(got)
	}
}

func TestDurableLockKey(t *testing.T) {
	a := durableLockKey(store.JobKey{Namespace: "a:b", Name: "c"})
	b := durableLockKey(store.JobKey{Namespace: "a", Name: "b:c"})
	if a == b || a != durableLockKey(store.JobKey{Namespace: "a:b", Name: "c"}) {
		t.Fatal("ambiguous lock identity")
	}
}
