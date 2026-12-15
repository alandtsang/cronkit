package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestClaimInstanceSharedBarrier(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: 30 * time.Second}
	for n := 0; n < 2; n++ {
		id := unique(t)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var state store.InstanceState
	if err := tx.QueryRowContext(ctx, "SELECT state FROM cron_instances WHERE namespace=? AND id=? FOR SHARE", i.Namespace, i.ID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	readCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	c, err := s.Claim(readCtx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	draining := i
	draining.State = store.Draining
	done := make(chan error, 1)
	go func() { done <- s.Heartbeat(ctx, draining) }()
	select {
	case err := <-done:
		t.Fatal("writer passed shared lock", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal("draining claim", err)
	}
	if err := s.Heartbeat(ctx, i); !errors.Is(err, store.ErrConflict) {
		t.Fatal("draining resurrection", err)
	}
	var pending int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace=? AND state='pending'", i.Namespace).Scan(&pending); err != nil || pending != 1 {
		t.Fatal(pending, err)
	}
	req.InstanceID = unique(t)
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("missing instance", err)
	}
}

func TestClaimInstanceConcurrentHeartbeat(t *testing.T) {
	db, s := database(t)
	db.SetMaxOpenConns(20)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	const total = 100
	expected := make(map[string]bool)
	for n := 0; n < total; n++ {
		id := unique(t)
		expected[id] = true
		if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
			t.Fatal(err)
		}
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: 30 * time.Second}
	var wg sync.WaitGroup
	results := make(chan store.Claim, total)
	for n := 0; n < 10; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < total; k++ {
				c, err := s.Claim(ctx, req)
				if errors.Is(err, store.ErrNoWork) {
					return
				}
				if err != nil {
					t.Error(err)
					return
				}
				results <- c
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for n := 0; n < 20; n++ {
			if err := s.Heartbeat(ctx, i); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	wg.Wait()
	close(results)
	seen := make(map[string]bool)
	for c := range results {
		if !expected[c.Trigger.ID] || seen[c.Trigger.ID] || c.Trigger.Attempt != 1 || c.Execution.TriggerID != c.Trigger.ID || c.Execution.InstanceID != i.ID {
			t.Fatal("invalid claim", c)
		}
		seen[c.Trigger.ID] = true
		if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: c.Trigger.ID, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != total {
		t.Fatal("claimed", len(seen))
	}
	var count, distinct int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(DISTINCT trigger_id) FROM cron_executions WHERE namespace=? AND state='success'", i.Namespace).Scan(&count, &distinct); err != nil || count != total || distinct != total {
		t.Fatal(count, distinct, err)
	}
}
