package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestInvariantBacklogReopen(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	other := createJob(t, ctx, s, unique(t))
	ids := make(map[string]bool)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		id := unique(t)
		ids[id] = true
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			got, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version})
			if err != nil || got.ID != id {
				t.Error(got, err)
			}
		}(id)
	}
	wg.Wait()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, reopened := database(t)
	for _, job := range []store.JobConfig{j, other} {
		if err := reopened.RegisterInstance(ctx, store.Instance{Namespace: job.Key.Namespace, ID: "worker", State: store.Online, Jobs: []string{"job"}}); err != nil {
			t.Fatal(err)
		}
	}
	req := store.ClaimRequest{Namespace: other.Key.Namespace, InstanceID: "worker", Jobs: []string{"job"}, TTL: time.Minute}
	if _, err := reopened.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	req.Namespace = j.Key.Namespace
	for i := 0; i < 100; i++ {
		c, err := reopened.Claim(ctx, req)
		if err != nil || !ids[c.Trigger.ID] || c.Trigger.Attempt != 1 {
			t.Fatal(c, err)
		}
		delete(ids, c.Trigger.ID)
		if _, err := reopened.RenewClaim(ctx, other.Key.Namespace, c.Trigger.ID, c.Token, time.Minute); !errors.Is(err, store.ErrClaimLost) {
			t.Fatal("cross namespace renew", err)
		}
		if err := reopened.Complete(ctx, store.Completion{Namespace: other.Key.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
			t.Fatal("cross namespace complete", err)
		}
		if err := reopened.Complete(ctx, store.Completion{Namespace: j.Key.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := reopened.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) || len(ids) != 0 {
		t.Fatal(len(ids), err)
	}
}

func TestInvariantRetryTerminal(t *testing.T) {
	for _, change := range []bool{false, true} {
		_, s := database(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		j := createJob(t, ctx, s, unique(t))
		j.Retry.MaxAttempts = 2
		j.Retry.InitialBackoff = 200 * time.Millisecond
		j, err := s.UpdateJob(ctx, j, j.Version)
		if err != nil {
			t.Fatal(err)
		}
		req := store.ClaimRequest{Namespace: j.Key.Namespace, InstanceID: "worker", Jobs: []string{"job"}, TTL: time.Minute}
		if err := s.RegisterInstance(ctx, store.Instance{Namespace: req.Namespace, ID: req.InstanceID, State: store.Online, Jobs: req.Jobs}); err != nil {
			t.Fatal(err)
		}
		id := unique(t)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
		want := 2
		if change {
			want = 1
		}
		for i := 1; i <= want; i++ {
			c, err := s.Claim(ctx, req)
			if err != nil || c.Trigger.ID != id || c.Trigger.Attempt != i {
				t.Fatal(c, err)
			}
			if change {
				if _, err := s.UpdateJob(ctx, j, j.Version); err != nil {
					t.Fatal(err)
				}
			}
			delay := time.Duration(0)
			if err := s.Complete(ctx, store.Completion{Namespace: req.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Failed, RetryAfter: &delay}); err != nil {
				t.Fatal(err)
			}
		}
		tr, err := s.GetTrigger(ctx, req.Namespace, id)
		if err != nil || tr.State != store.Completed {
			t.Fatal(tr, err)
		}
		if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
			t.Fatal(err)
		}
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: req.Namespace, TriggerID: id})
		if err != nil || len(p.Items) != want {
			t.Fatal(p, err)
		}
		for _, e := range p.Items {
			if e.State != store.Failed {
				t.Fatal(e)
			}
		}
	}
}
