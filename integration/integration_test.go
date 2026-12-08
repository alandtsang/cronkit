package integration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/locker"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	rl "github.com/alandtsang/cronkit/locker/redis"
	"github.com/alandtsang/cronkit/store"
	ms "github.com/alandtsang/cronkit/store/mysql"
	_ "github.com/go-sql-driver/mysql"
	redis "github.com/redis/go-redis/v9"
)

func unique(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

func database(t *testing.T) (*sql.DB, *ms.Store) {
	t.Helper()
	dsn := os.Getenv("CRONKIT_MYSQL_DSN")
	if dsn == "" {
		t.Fatal("CRONKIT_MYSQL_DSN required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := ms.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	s, err := ms.New(db)
	if err != nil {
		t.Fatal(err)
	}
	return db, s
}

func createJob(t *testing.T, ctx context.Context, s store.Store, ns string) store.JobConfig {
	t.Helper()
	j, err := s.CreateJob(ctx, store.JobConfig{Key: store.JobKey{Namespace: ns, Name: "job"}, Schedule: "* * * * *", Timezone: "UTC", Enabled: true, Concurrency: store.Forbid})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestMySQLQueue(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ns := unique(t)
	j := createJob(t, ctx, s, ns)
	at := time.Now().UTC().Truncate(time.Minute)
	key, err := store.ScheduledDedupKey(j.Key, at)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 100)
	for i := 0; i < 100; i++ {
		id := unique(t)
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			tr, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Scheduled, DedupKey: key, ConfigVersion: j.Version, ScheduledAt: at})
			if err != nil {
				t.Error(err)
				return
			}
			ids <- tr.ID
		}(id)
	}
	wg.Wait()
	close(ids)
	var id string
	for v := range ids {
		if id != "" && id != v {
			t.Fatal("duplicate logical trigger")
		}
		id = v
	}
	if id == "" {
		t.Fatal("no trigger")
	}
	claims := make(chan store.Claim, 10)
	for i := 0; i < 10; i++ {
		instance := unique(t)
		if err := s.RegisterInstance(ctx, store.Instance{Namespace: ns, ID: instance, State: store.Online, Jobs: []string{"job"}}); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func(instance string) {
			defer wg.Done()
			c, err := s.Claim(ctx, store.ClaimRequest{Namespace: ns, InstanceID: instance, Jobs: []string{"job"}, TTL: 10 * time.Second})
			if errors.Is(err, store.ErrNoWork) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			claims <- c
		}(instance)
	}
	wg.Wait()
	close(claims)
	if len(claims) != 1 {
		t.Fatalf("claims=%d", len(claims))
	}
	c := <-claims
	if _, err := s.RenewClaim(ctx, ns, id, c.Token, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); err != nil {
		t.Fatal(err)
	}
	tr, err := s.GetTrigger(ctx, ns, id)
	if err != nil || tr.State != store.Completed {
		t.Fatal(tr, err)
	}
	page, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns, Limit: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0].State != store.Succeeded {
		t.Fatal(page, err)
	}
	if err := s.Complete(ctx, store.Completion{Namespace: ns, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
}

func TestMySQLRecovery(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ns := unique(t)
	j := createJob(t, ctx, s, ns)
	instance := unique(t)
	if err := s.RegisterInstance(ctx, store.Instance{Namespace: ns, ID: instance, State: store.Online, Jobs: []string{"job"}}); err != nil {
		t.Fatal(err)
	}
	key, err := store.ManualDedupKey(j.Key, "request")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := s.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version})
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Claim(ctx, store.ClaimRequest{Namespace: ns, InstanceID: instance, Jobs: []string{"job"}, TTL: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, err := s.RecoverExpired(ctx, ns, 100)
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not recovered")
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, err := s.GetTrigger(ctx, ns, tr.ID)
	if err != nil || got.State != store.Lost {
		t.Fatal(got, err)
	}
	e, err := s.GetExecution(ctx, ns, c.Execution.ID)
	if err != nil || e.State != store.ExecutionLost {
		t.Fatal(e, err)
	}
	if _, err := s.RenewClaim(ctx, ns, tr.ID, c.Token, time.Second); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
}

func exerciseLocker(t *testing.T, l locker.Locker) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	key := unique(t)
	var wg sync.WaitGroup
	wins := make(chan locker.Lease, 20)
	for i := 0; i < 20; i++ {
		owner := unique(t)
		wg.Add(1)
		go func(owner string) {
			defer wg.Done()
			a, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: owner, TTL: 10 * time.Second})
			if errors.Is(err, locker.ErrHeld) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			wins <- a
		}(owner)
	}
	wg.Wait()
	close(wins)
	if len(wins) != 1 {
		t.Fatalf("lock winners=%d", len(wins))
	}
	a := <-wins
	if err := a.Renew(ctx, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := a.Release(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "next", TTL: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release(ctx)
	if err := a.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := a.Renew(ctx, time.Second); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if fa, ok := a.(locker.FencedLease); ok {
		if b.(locker.FencedLease).FencingToken() <= fa.FencingToken() {
			t.Fatal("fence did not increase")
		}
	}
}

func TestMySQLLocker(t *testing.T) {
	db, _ := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	exerciseLocker(t, l)
}

func TestRedisLocker(t *testing.T) {
	addr := os.Getenv("CRONKIT_REDIS_ADDR")
	if addr == "" {
		t.Fatal("CRONKIT_REDIS_ADDR required")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	l, err := rl.New(client, "cronkit:test:")
	if err != nil {
		t.Fatal(err)
	}
	exerciseLocker(t, l)
}

func TestDurableManagers(t *testing.T) {
	db, s := database(t)
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ns := unique(t)
	calls := make(chan struct{}, 10)
	for i := 0; i < 2; i++ {
		m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 50 * time.Millisecond, LeaseTTL: 6 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(context.Context) error { calls <- struct{}{}; return nil }}); err != nil {
			t.Fatal(err)
		}
		if err := m.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := m.Shutdown(c); err != nil {
				t.Error(err)
			}
		})
		if _, err := m.Trigger(ctx, "job", "same-request"); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-calls:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) == 1 && p.Items[0].State == store.Succeeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(p)
		}
		time.Sleep(50 * time.Millisecond)
	}
	select {
	case <-calls:
		t.Fatal("duplicate handler execution")
	case <-time.After(300 * time.Millisecond):
	}
}
