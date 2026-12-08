package cronkit

import (
	"context"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker/memory"
	"github.com/alandtsang/cronkit/store"
)

type finalizingStore struct {
	store.Store
	entered chan struct{}
	renewed chan struct{}
}

func (f *finalizingStore) GetJob(_ context.Context, k store.JobKey) (store.JobConfig, error) {
	return store.JobConfig{Key: k, Enabled: true, Version: 1, Concurrency: store.Allow}, nil
}

func (f *finalizingStore) RenewClaim(ctx context.Context, ns, id, token string, ttl time.Duration) (time.Time, error) {
	select {
	case <-f.entered:
		select {
		case f.renewed <- struct{}{}:
		default:
		}
	default:
	}
	return time.Now().Add(ttl), nil
}

func (f *finalizingStore) Complete(ctx context.Context, c store.Completion) error {
	close(f.entered)
	// Wait for a renewal during completion. Completion may have a shorter
	// budget than a ticker period; this test starts the handler halfway through it.
	select {
	case <-f.renewed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestDurableRenewDuringCompletion(t *testing.T) {
	f := &finalizingStore{entered: make(chan struct{}), renewed: make(chan struct{}, 1)}
	errs := make(chan error, 8)
	m, err := NewDurable(DurableOptions{Store: f, Locker: memory.New(), Namespace: "ns", InstanceID: "worker", LeaseTTL: 900 * time.Millisecond, OnError: func(e error) { errs <- e }})
	if err != nil {
		t.Fatal(err)
	}
	m.handlers["job"] = func(context.Context) error { time.Sleep(150 * time.Millisecond); return nil }
	m.executeClaim(context.Background(), store.Claim{Trigger: store.Trigger{ID: "t", Job: store.JobKey{Namespace: "ns", Name: "job"}, ConfigVersion: 1}, Token: "token"})
	select {
	case err := <-errs:
		t.Fatal(err)
	default:
	}
	select {
	case <-f.entered:
	default:
		t.Fatal("completion not entered")
	}
}
