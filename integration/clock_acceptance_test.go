package integration

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
)

// A dedicated one-connection pool confines SET timestamp to this test.
// Verify the effective SQL clock rather than assuming server support.
func setTestClock(t *testing.T, ctx context.Context, db *sql.DB, at time.Time) {
	t.Helper()
	if _, err := db.ExecContext(ctx, "SET SESSION timestamp = ?", at.Unix()); err != nil {
		t.Fatal(err)
	}
	var got time.Time
	if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&got); err != nil || !got.Equal(at) {
		t.Fatal("session clock mismatch", got, at, err)
	}
}

func TestClockClaimBoundaries(t *testing.T) {
	db, s := database(t)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer db.Exec("SET SESSION timestamp = 0")
	base := time.Now().UTC().Truncate(time.Second)
	setTestClock(t, ctx, db, base)
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	req := store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute}
	c, err := s.Claim(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	setTestClock(t, ctx, db, base.Add(-time.Minute))
	until, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute)
	if err != nil || !until.After(c.LeaseUntil) {
		t.Fatal(until, c.LeaseUntil, err)
	}
	if n, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	setTestClock(t, ctx, db, base.Add(2*time.Minute))
	if _, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	completion := store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}
	if err := s.Complete(ctx, completion); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	if n, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	setTestClock(t, ctx, db, base.Add(-time.Minute))
	if err := s.Complete(ctx, completion); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	if _, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	e, err := s.GetExecution(ctx, i.Namespace, c.Execution.ID)
	if err != nil || e.State != store.ExecutionLost {
		t.Fatal(e, err)
	}
	i.State = store.Draining
	if err := s.Heartbeat(ctx, i); err != nil {
		t.Fatal(err)
	}
	setTestClock(t, ctx, db, base.Add(3*time.Minute))
	i.State = store.Online
	if err := s.Heartbeat(ctx, i); !errors.Is(err, store.ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, req); !errors.Is(err, store.ErrNoWork) {
		t.Fatal(err)
	}
}

func TestClockMySQLLocker(t *testing.T) {
	db, _ := database(t)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer db.Exec("SET SESSION timestamp = 0")
	base := time.Now().UTC().Truncate(time.Second)
	setTestClock(t, ctx, db, base)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	key := unique(t)
	a, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "a", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	setTestClock(t, ctx, db, base.Add(-time.Minute))
	if err := a.Renew(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute}); !errors.Is(err, locker.ErrHeld) {
		t.Fatal(err)
	}
	setTestClock(t, ctx, db, base.Add(2*time.Minute))
	b, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if b.(locker.FencedLease).FencingToken() <= a.(locker.FencedLease).FencingToken() {
		t.Fatal("fence did not advance")
	}
	setTestClock(t, ctx, db, base.Add(-time.Minute))
	if err := a.Renew(ctx, time.Minute); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := a.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := b.Release(ctx); err != nil {
		t.Fatal(err)
	}
}
