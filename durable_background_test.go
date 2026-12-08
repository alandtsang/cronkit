package cronkit

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker/memory"
	"github.com/alandtsang/cronkit/store"
)

type backgroundPanicStore struct {
	store.Store
	claims     int32
	heartbeats int32
	reads      int32
}

func (s *backgroundPanicStore) GetJob(_ context.Context, k store.JobKey) (store.JobConfig, error) {
	if atomic.AddInt32(&s.reads, 1) == 2 {
		panic("reconcile panic")
	}
	return store.JobConfig{Key: k, Enabled: true, Version: 1, Schedule: "0 0 1 1 *", Timezone: "UTC", Concurrency: store.Allow}, nil
}
func (s *backgroundPanicStore) RegisterInstance(context.Context, store.Instance) error { return nil }
func (s *backgroundPanicStore) Claim(context.Context, store.ClaimRequest) (store.Claim, error) {
	if atomic.AddInt32(&s.claims, 1) == 1 {
		panic("claim panic")
	}
	return store.Claim{}, store.ErrNoWork
}
func (s *backgroundPanicStore) Heartbeat(_ context.Context, i store.Instance) error {
	if i.State == store.Draining {
		panic("drain panic")
	}
	if atomic.AddInt32(&s.heartbeats, 1) == 1 {
		panic("heartbeat panic")
	}
	return nil
}
func (s *backgroundPanicStore) RecoverExpired(context.Context, string, int) (int, error) {
	return 0, nil
}

func TestDurableBackgroundPanicIsolation(t *testing.T) {
	s := &backgroundPanicStore{}
	errs := make(chan error, 32)
	m, err := NewDurable(DurableOptions{Store: s, Locker: memory.New(), Namespace: "ns", InstanceID: "worker", Workers: 1, LeaseTTL: 3 * time.Second, PollInterval: 20 * time.Millisecond, HeartbeatInterval: 20 * time.Millisecond, ReconcileInterval: 20 * time.Millisecond, OnError: func(e error) {
		select {
		case errs <- e:
		default:
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	m.handlers["job"] = func(context.Context) error { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(ctx)
	seen := map[string]bool{}
	for len(seen) < 3 {
		select {
		case e := <-errs:
			for _, name := range []string{"claim panic", "heartbeat panic", "reconcile panic"} {
				if strings.Contains(e.Error(), name) {
					seen[name] = true
				}
			}
		case <-ctx.Done():
			t.Fatal(seen, ctx.Err())
		}
	}
	for atomic.LoadInt32(&s.claims) < 2 || atomic.LoadInt32(&s.heartbeats) < 2 || atomic.LoadInt32(&s.reads) < 3 {
		select {
		case <-ctx.Done():
			t.Fatal("background loop did not recover")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err = m.Shutdown(ctx); err == nil || !strings.Contains(err.Error(), "drain panic") {
		t.Fatal(err)
	}
	if err = m.Shutdown(ctx); err == nil || !strings.Contains(err.Error(), "drain panic") {
		t.Fatal(err)
	}
}
