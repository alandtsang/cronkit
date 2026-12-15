package integration

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestEnqueueSharedAdmission(t *testing.T) {
	db, s := database(t)
	db.SetMaxOpenConns(20)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	makeTrigger := func(id, key string) store.Trigger {
		return store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + key, ConfigVersion: j.Version}
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		tr := makeTrigger(unique(t), fmt.Sprint(i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.Enqueue(ctx, tr)
			if err != nil || got.ID != tr.ID {
				t.Errorf("distinct enqueue: %v %v", got, err)
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	first := makeTrigger(unique(t), "first")
	if _, err := s.Enqueue(ctx, first); err != nil {
		t.Fatal(err)
	}
	collision := makeTrigger(first.ID, "different")
	if _, err := s.Enqueue(ctx, collision); !errors.Is(err, store.ErrConflict) {
		t.Fatal("primary collision", err)
	}
	other := first
	other.ID = unique(t)
	other.TargetInstance = "different"
	if _, err := s.Enqueue(ctx, other); !errors.Is(err, store.ErrConflict) {
		t.Fatal("dedup collision", err)
	}
	j.Enabled = false
	if _, err := s.UpdateJob(ctx, j, j.Version); err != nil {
		t.Fatal(err)
	}
	replay := first
	replay.ID = unique(t)
	if got, err := s.Enqueue(ctx, replay); err != nil || got.ID != first.ID {
		t.Fatal("disabled replay", got, err)
	}
	if _, err := s.Enqueue(ctx, makeTrigger(unique(t), "disabled")); !errors.Is(err, store.ErrJobDisabled) {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace=?", j.Key.Namespace).Scan(&count); err != nil || count != 101 {
		t.Fatal(count, err)
	}
}

func TestEnqueueSharedWriterBarrier(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR SHARE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	// Admission must succeed while another reader holds a shared lock.
	readCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	tr := store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: "m:barrier", ConfigVersion: version}
	if _, err := s.Enqueue(readCtx, tr); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		j.Enabled = false
		_, err := s.UpdateJob(ctx, j, version)
		done <- err
	}()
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
}
