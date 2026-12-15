//go:build cronkit_mysql_acceptance
// +build cronkit_mysql_acceptance

package cronkit

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	_ "github.com/go-sql-driver/mysql"
)

type reconcileCountingStore struct {
	store.Store
	loads int
}

func (s *reconcileCountingStore) GetJob(ctx context.Context, key store.JobKey) (store.JobConfig, error) {
	s.loads++
	return s.Store.GetJob(ctx, key)
}

func TestSchedulerMySQLReconcileRollback(t *testing.T) {
	dsn := os.Getenv("CRONKIT_MYSQL_DSN")
	if dsn == "" {
		t.Fatal("CRONKIT_MYSQL_DSN required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := ms.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	s, err := ms.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := durableID()
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.CreateJob(ctx, store.JobConfig{Key: store.JobKey{Namespace: ns, Name: "job"}, Schedule: "* * * * *", Timezone: "UTC", Enabled: true, Concurrency: store.Forbid})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Minute)
	parsed, err := parseDurableSchedule(j)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := &reconcileCountingStore{Store: s}
	c := &controlledSchedulerClock{now: at, steps: make(chan time.Time), ready: make(chan struct{})}
	m := &DurableManager{schedulerClock: c, opts: DurableOptions{Store: wrapped, Namespace: ns, LeaseTTL: 6 * time.Second, ReconcileInterval: time.Second, MisfireGrace: 5 * time.Second}}
	m.wg.Add(1)
	go m.scheduleLoop(ctx, []durableSchedule{{job: j, schedule: parsed, next: at}}, []string{"job"})
	defer func() { cancel(); m.wg.Wait() }()
	ready := func() {
		t.Helper()
		select {
		case <-c.ready:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	check := func(want int) {
		t.Helper()
		var count, distinct int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(DISTINCT dedup_key) FROM cron_triggers WHERE namespace=?", ns).Scan(&count, &distinct); err != nil {
			t.Fatal(err)
		}
		if count != want || distinct != want {
			t.Fatal(count, distinct, want)
		}
	}
	ready()
	check(1)
	for _, step := range []struct {
		at   time.Time
		want int
	}{{at.Add(time.Minute), 2}, {at, 2}, {at.Add(time.Minute), 2}, {at.Add(time.Minute + time.Second), 2}, {at.Add(2 * time.Minute), 3}} {
		select {
		case c.steps <- step.at:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		ready()
		check(step.want)
	}
	if wrapped.loads < 3 {
		t.Fatal("reconcile not exercised", wrapped.loads)
	}
}
