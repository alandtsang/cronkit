package integration

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type latencyStore struct {
	store.Store
	mu      sync.Mutex
	samples map[string][]time.Duration
}

func (s *latencyStore) record(op string, start time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.samples[op] = append(s.samples[op], time.Since(start))
}

func (s *latencyStore) Heartbeat(ctx context.Context, i store.Instance) error {
	defer s.record("Heartbeat", time.Now())
	return s.Store.Heartbeat(ctx, i)
}

func (s *latencyStore) Enqueue(ctx context.Context, tr store.Trigger) (store.Trigger, error) {
	defer s.record("Enqueue", time.Now())
	return s.Store.Enqueue(ctx, tr)
}

func (s *latencyStore) Claim(ctx context.Context, req store.ClaimRequest) (store.Claim, error) {
	defer s.record("Claim", time.Now())
	return s.Store.Claim(ctx, req)
}

func (s *latencyStore) Complete(ctx context.Context, c store.Completion) error {
	defer s.record("Complete", time.Now())
	return s.Store.Complete(ctx, c)
}

func (s *latencyStore) RenewClaim(ctx context.Context, ns, id, token string, ttl time.Duration) (time.Time, error) {
	defer s.record("RenewClaim", time.Now())
	return s.Store.RenewClaim(ctx, ns, id, token, ttl)
}

func (s *latencyStore) RecoverExpired(ctx context.Context, ns string, limit int) (int, error) {
	defer s.record("RecoverExpired", time.Now())
	return s.Store.RecoverExpired(ctx, ns, limit)
}

func TestClockWriterLatency(t *testing.T) {
	_, raw := database(t)
	s := &latencyStore{Store: raw, samples: make(map[string][]time.Duration)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 100; k++ {
		if err := s.Heartbeat(ctx, i); err != nil {
			t.Fatal(err)
		}
		id := unique(t)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
		c, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute); err != nil {
			t.Fatal(err)
		}
		if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
			t.Fatal(err)
		}
		if n, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
	for _, op := range []string{"Heartbeat", "Enqueue", "Claim", "Complete", "RenewClaim", "RecoverExpired"} {
		v := s.samples[op]
		if len(v) != 100 {
			t.Fatal(op, len(v))
		}
		sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
		t.Logf("WRITER_LATENCY op=%s count=%d p50=%s p95=%s p99=%s max=%s", op, len(v), v[49], v[94], v[98], v[99])
	}
}
