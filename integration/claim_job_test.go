package integration

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	driver "github.com/go-sql-driver/mysql"
)

func waitClaimLock(t *testing.T, ctx context.Context, db *sql.DB, table string) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		var n int
		err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM performance_schema.data_lock_waits w JOIN performance_schema.data_locks r ON r.ENGINE=w.ENGINE AND r.ENGINE_LOCK_ID=w.REQUESTING_ENGINE_LOCK_ID WHERE r.OBJECT_SCHEMA=DATABASE() AND r.OBJECT_NAME=?", table).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("no observed lock wait", table)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestClaimJobWriterFirst(t *testing.T) {
	for _, pause := range []bool{false, true} {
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
		if _, err := tx.ExecContext(ctx, "UPDATE cron_jobs SET enabled=?, version=version+1 WHERE namespace=? AND job_name=?", !pause, j.Key.Namespace, j.Key.Name); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
			done <- err
		}()
		waitClaimLock(t, ctx, db, "cron_jobs")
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
		if err != nil || tr.State != store.Cancelled {
			t.Fatal(tr, err)
		}
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
}

func TestClaimFirstDrainingBarrier(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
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
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR UPDATE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	claimed := make(chan error, 1)
	go func() { _, err := s.Claim(ctx, req); claimed <- err }()
	waitClaimLock(t, ctx, db, "cron_jobs")
	draining := i
	draining.State = store.Draining
	writer := make(chan error, 1)
	go func() { writer <- s.Heartbeat(ctx, draining) }()
	waitClaimLock(t, ctx, db, "cron_instances")
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, done := range []chan error{claimed, writer} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestClaimJobSharedReaders(t *testing.T) {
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
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR SHARE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	readCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	c, err := s.Claim(readCtx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
	if err != nil || c.Trigger.ID != id {
		t.Fatal(c, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=? AND state='success'", i.Namespace).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestClaimJobWriterRollback(t *testing.T) {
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
	if _, err := tx.ExecContext(ctx, "UPDATE cron_jobs SET enabled=0, version=version+1 WHERE namespace=? AND job_name=?", j.Key.Namespace, j.Key.Name); err != nil {
		t.Fatal(err)
	}
	type result struct {
		claim store.Claim
		err   error
	}
	done := make(chan result, 1)
	go func() {
		c, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
		done <- result{c, err}
	}()
	waitClaimLock(t, ctx, db, "cron_jobs")
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil || r.claim.Trigger.ID != id {
			t.Fatal(r.claim, r.err)
		}
		if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: r.claim.Token, State: store.Succeeded}); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=? AND state='success'", i.Namespace).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestClaimJobWriterAfterSharedLock(t *testing.T) {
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
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR SHARE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.ExecContext(ctx, "UPDATE cron_jobs SET enabled=0, version=version+1 WHERE namespace=? AND job_name=?", j.Key.Namespace, j.Key.Name)
		done <- err
	}()
	waitClaimLock(t, ctx, db, "cron_jobs")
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
	if _, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
	tr, err := s.GetTrigger(ctx, i.Namespace, id)
	if err != nil || tr.State != store.Cancelled {
		t.Fatal(tr, err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestClaimJobRealDeadlock(t *testing.T) {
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
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR UPDATE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	type result struct {
		claim store.Claim
		err   error
	}
	done := make(chan result, 1)
	go func() {
		c, err := s.Claim(ctx, req)
		done <- result{c, err}
	}()
	waitClaimLock(t, ctx, db, "cron_jobs")
	_, writerErr := tx.ExecContext(ctx, "UPDATE cron_triggers SET available_at=available_at WHERE id=?", id)
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Fatal(err)
	}
	var r result
	select {
	case r = <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	isDeadlock := func(err error) bool {
		var e *driver.MySQLError
		return errors.As(err, &e) && e.Number == 1213
	}
	if isDeadlock(writerErr) && r.err == nil {
		t.Log("deadlock victim: writer")
	} else if writerErr == nil && isDeadlock(r.err) {
		t.Log("deadlock victim: claim")
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		tr, err := s.GetTrigger(ctx, i.Namespace, id)
		if err != nil || tr.State != store.Pending || tr.Attempt != 0 {
			t.Fatal(tr, err)
		}
		r.claim, r.err = s.Claim(ctx, req)
	} else {
		t.Fatalf("expected exactly one deadlock victim: writer=%v claim=%v", writerErr, r.err)
	}
	if r.err != nil || r.claim.Trigger.ID != id || r.claim.Trigger.Attempt != 1 {
		t.Fatal(r.claim, r.err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: r.claim.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	var total, success int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*), SUM(state='success') FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&total, &success); err != nil || total != 1 || success != 1 {
		t.Fatal(total, success, err)
	}
}

func TestClaimJobWeightedDeadlock(t *testing.T) {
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
	// Give the competing writer substantially more undo records than Claim.
	var extras []string
	for k := 0; k < 32; k++ {
		extra := unique(t)
		extras = append(extras, extra)
		if _, err := s.Enqueue(ctx, store.Trigger{ID: extra, Job: j.Key, Type: store.Manual, DedupKey: "m:" + extra, ConfigVersion: j.Version, TargetInstance: "other-instance"}); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR UPDATE", j.Key.Namespace, j.Key.Name).Scan(&version); err != nil {
		t.Fatal(err)
	}
	for _, extra := range extras {
		if _, err := tx.ExecContext(ctx, "UPDATE cron_triggers SET requested_by='weighted-writer' WHERE id=?", extra); err != nil {
			t.Fatal(err)
		}
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	type result struct {
		claim store.Claim
		err   error
	}
	done := make(chan result, 1)
	go func() {
		c, err := s.Claim(ctx, req)
		done <- result{c, err}
	}()
	waitClaimLock(t, ctx, db, "cron_jobs")
	_, writerErr := tx.ExecContext(ctx, "UPDATE cron_triggers SET available_at=available_at WHERE id=?", id)
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Fatal(err)
	}
	var r result
	select {
	case r = <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	isDeadlock := func(err error) bool {
		var e *driver.MySQLError
		return errors.As(err, &e) && e.Number == 1213
	}
	if isDeadlock(writerErr) && r.err == nil {
		t.Fatal("weighted deadlock selected writer instead of claim")
	} else if writerErr == nil && isDeadlock(r.err) {
		t.Log("deadlock victim: claim")
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		tr, err := s.GetTrigger(ctx, i.Namespace, id)
		if err != nil || tr.State != store.Pending || tr.Attempt != 0 {
			t.Fatal(tr, err)
		}
		r.claim, r.err = s.Claim(ctx, req)
	} else {
		t.Fatalf("expected exactly one deadlock victim: writer=%v claim=%v", writerErr, r.err)
	}
	if r.err != nil || r.claim.Trigger.ID != id || r.claim.Trigger.Attempt != 1 {
		t.Fatal(r.claim, r.err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: r.claim.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	var total, success int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*), SUM(state='success') FROM cron_executions WHERE namespace=?", i.Namespace).Scan(&total, &success); err != nil || total != 1 || success != 1 {
		t.Fatal(total, success, err)
	}
}
