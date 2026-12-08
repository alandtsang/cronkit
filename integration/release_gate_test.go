package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	driver "github.com/go-sql-driver/mysql"
)

func TestRealCompletionDeadlockRetry(t *testing.T) {
	db, base := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	ns := unique(t)
	j := createJob(t, ctx, base, ns)
	j.Retry.MaxAttempts = 2
	j.Retry.InitialBackoff = time.Second
	j, err := base.UpdateJob(ctx, j, j.Version)
	if err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if err := base.RegisterInstance(ctx, store.Instance{Namespace: ns, ID: id, State: store.Online, Jobs: []string{"job"}}); err != nil {
		t.Fatal(err)
	}
	key, err := store.ManualDedupKey(j.Key, "deadlock")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := base.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version})
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.Claim(ctx, store.ClaimRequest{Namespace: ns, InstanceID: id, Jobs: []string{"job"}, TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	var retries int32
	s, err := ms.NewWithDeadlockClassifier(db, func(e error) bool {
		var mysqlErr *driver.MySQLError
		if errors.As(e, &mysqlErr) && mysqlErr.Number == 1213 {
			atomic.AddInt32(&retries, 1)
			return true
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}

	// Make the opposing transaction heavier than Complete so InnoDB prefers
	// rolling back the latter. All rows belong to this test namespace.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < 64; i++ {
		if _, err := tx.ExecContext(ctx, "INSERT INTO cron_instances (namespace,id,hostname,state,jobs,heartbeat_at) VALUES (?,?,'','online','[]',UTC_TIMESTAMP(6))", ns, fmt.Sprintf("weight-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	var blockerID uint64
	if err := tx.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&blockerID); err != nil {
		t.Fatal(err)
	}
	var version uint64
	if err := tx.QueryRowContext(ctx, "SELECT version FROM cron_jobs WHERE namespace=? AND job_name=? FOR UPDATE", ns, "job").Scan(&version); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	delay := time.Second
	go func() {
		result <- s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: tr.ID, ClaimToken: c.Token, State: store.Failed, RetryAfter: &delay})
	}()
	// Observe Complete waiting on this exact job row before closing the cycle.
	// Requires performance_schema visibility (the integration root user has it).
	for {
		var n int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM performance_schema.data_lock_waits w
JOIN performance_schema.data_locks l ON l.ENGINE=w.ENGINE AND l.ENGINE_LOCK_ID=w.BLOCKING_ENGINE_LOCK_ID
JOIN performance_schema.threads th ON th.THREAD_ID=w.BLOCKING_THREAD_ID
WHERE l.OBJECT_SCHEMA=DATABASE() AND l.OBJECT_NAME='cron_jobs' AND th.PROCESSLIST_ID=?`, blockerID).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		select {
		case e := <-result:
			t.Fatalf("completion returned before deadlock: %v", e)
		case <-ctx.Done():
			t.Fatalf("waiting for completion job lock: %v", ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	var locked string
	if err := tx.QueryRowContext(ctx, "SELECT id FROM cron_triggers WHERE id=? FOR UPDATE", tr.ID).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if atomic.LoadInt32(&retries) < 1 {
		t.Fatal("no server deadlock classified")
	}
	got, err := base.GetTrigger(ctx, ns, tr.ID)
	if err != nil || got.State != store.Pending || got.Attempt != 1 {
		t.Fatal(got, err)
	}
	p, err := base.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns, TriggerID: tr.ID})
	if err != nil || len(p.Items) != 1 || p.Items[0].State != store.Failed {
		t.Fatal(p, err)
	}
}

func TestActualCronBoundary(t *testing.T) {
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	ns := unique(t)
	// Start with a calendar that will not run during this test, then update
	// from another instance. Allow at least ten seconds for reconciliation.
	calls := make(chan struct{}, 8)
	var managers []*cronkit.DurableManager
	for i := 0; i < 2; i++ {
		m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 50 * time.Millisecond, ReconcileInterval: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 31 2 *", Enabled: true, Handler: func(context.Context) error { calls <- struct{}{}; return nil }}); err != nil {
			t.Fatal(err)
		}
		if err := m.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			c, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if err := m.Shutdown(c); err != nil {
				t.Error(err)
			}
		})
		managers = append(managers, m)
	}
	a, b := managers[0], managers[1]
	paused, err := a.Pause(ctx, "job")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.UpdateSchedule(ctx, "job", "* * * * *", "UTC", paused.Version); err != nil {
		t.Fatal(err)
	}
	slot := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	if time.Until(slot) < 10*time.Second {
		select {
		case <-time.After(time.Until(slot) + time.Second):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		slot = slot.Add(time.Minute)
	}
	if _, err := b.Resume(ctx, "job"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-calls:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Allow both schedulers and workers to settle, then inspect the actual
	// nominal UTC slot and persisted execution, not just handler count.
	select {
	case <-time.After(2 * time.Second):
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cron_triggers WHERE namespace=? AND trigger_type='scheduled' AND scheduled_at=?", ns, slot).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
	if err != nil || len(p.Items) != 1 || p.Items[0].State != store.Succeeded {
		t.Fatal(p, err)
	}
	select {
	case <-calls:
		t.Fatal("duplicate handler")
	default:
	}
}
