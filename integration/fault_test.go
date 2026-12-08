package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestRetryHistoryAndConfigCAS(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ns := unique(t)
	j := createJob(t, ctx, s, ns)
	j.Retry.MaxAttempts = 2
	j.Retry.InitialBackoff = 200 * time.Millisecond
	j, err := s.UpdateJob(ctx, j, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	instance := unique(t)
	if err := s.RegisterInstance(ctx, store.Instance{Namespace: ns, ID: instance, State: store.Online, Jobs: []string{"job"}}); err != nil {
		t.Fatal(err)
	}
	key, err := store.ManualDedupKey(j.Key, "retry")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := s.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version})
	if err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: ns, InstanceID: instance, Jobs: []string{"job"}, TTL: 10 * time.Second}
	c, err := s.Claim(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	delay := j.Retry.InitialBackoff
	if err := s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: tr.ID, ClaimToken: c.Token, State: store.Failed, RetryAfter: &delay}); err != nil {
		t.Fatal(err)
	}
	pending, err := s.GetTrigger(ctx, ns, tr.ID)
	if err != nil || pending.State != store.Pending {
		t.Fatal(pending, err)
	}
	var next store.Claim
	for {
		next, err = s.Claim(ctx, req)
		if err == nil {
			break
		}
		if !errors.Is(err, store.ErrNoWork) {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	if next.Trigger.Attempt != 2 || next.Token == c.Token {
		t.Fatal(next)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: tr.ID, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: tr.ID, ClaimToken: next.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	q := store.ExecutionQuery{Namespace: ns, TriggerID: tr.ID, Limit: 1}
	p, err := s.ListExecutions(ctx, q)
	if err != nil || len(p.Items) != 1 || p.Next == "" || p.Items[0].Attempt != 2 {
		t.Fatal(p, err)
	}
	q.After = p.Next
	p, err = s.ListExecutions(ctx, q)
	if err != nil || len(p.Items) != 1 || p.Next != "" || p.Items[0].Attempt != 1 {
		t.Fatal(p, err)
	}
	old := j.Version
	j.Enabled = false
	j, err = s.UpdateJob(ctx, j, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateJob(ctx, j, old); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	key, err = store.ManualDedupKey(j.Key, "paused")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version}); !errors.Is(err, store.ErrJobDisabled) {
		t.Fatal(err)
	}
}

func TestConcurrentConfigCAS(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		go func() { _, err := s.UpdateJob(ctx, j, j.Version); results <- err }()
	}
	wins := 0
	for i := 0; i < 10; i++ {
		err := <-results
		if err == nil {
			wins++
		} else if !errors.Is(err, store.ErrConflict) {
			t.Error(err)
		}
	}
	if wins != 1 {
		t.Fatalf("CAS winners=%d", wins)
	}
}
