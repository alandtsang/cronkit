package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestClaimDrainingWriterFirst(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE cron_instances SET state='draining' WHERE namespace=? AND id=?", i.Namespace, i.ID); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	done := make(chan error, 1)
	go func() {
		_, err := s.Claim(ctx, req)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatal("claim passed uncommitted writer", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, store.ErrNoWork) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	tr, err := s.GetTrigger(ctx, i.Namespace, id)
	if err != nil || tr.State != store.Pending {
		t.Fatal(tr, err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
