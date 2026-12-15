package integration

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	rl "github.com/alandtsang/cronkit/locker/redis"
	"github.com/alandtsang/cronkit/store"
	redis "github.com/redis/go-redis/v9"
)

func TestDualProviderManager(t *testing.T) {
	root := os.Getenv("CRONKIT_CLOCKFAULT_DIR")
	if root == "" {
		t.Skip("isolated provider clock harness only")
	}
	for _, provider := range []string{"redis", "mysql"} {
		t.Run(provider, func(t *testing.T) {
			db, s := database(t)
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			client := redis.NewClient(&redis.Options{Addr: os.Getenv("CRONKIT_REDIS_ADDR")})
			defer client.Close()
			l, err := rl.New(client, "dual:"+unique(t)+":")
			if err != nil {
				t.Fatal(err)
			}
			ns := unique(t)
			entered := make(chan struct{})
			cancelled := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 20 * time.Millisecond, LeaseTTL: 3 * time.Second, RecoveryInterval: time.Hour})
			if err != nil {
				t.Fatal(err)
			}
			if err := m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Concurrency: cronkit.Forbid, Handler: func(h context.Context) error {
				close(entered)
				<-h.Done()
				close(cancelled)
				<-release
				return nil
			}}); err != nil {
				t.Fatal(err)
			}
			if err := m.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer func() {
				unblock()
				stop, done := context.WithTimeout(context.Background(), 5*time.Second)
				defer done()
				if err := m.Shutdown(stop); err != nil {
					t.Error(err)
				}
			}()
			if _, err := m.Trigger(ctx, "job", "dual"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			p := filepath.Join(root, provider, "offset")
			set := func(v string) {
				t.Helper()
				if err := os.WriteFile(p+".tmp", []byte(v), 0644); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(p+".tmp", p); err != nil {
					t.Fatal(err)
				}
			}
			defer set("0")
			set("180")
			var sqlNow time.Time
			if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&sqlNow); err != nil {
				t.Fatal(err)
			}
			redisNow, err := client.Time(ctx).Result()
			if err != nil {
				t.Fatal(err)
			}
			delta := redisNow.Sub(sqlNow).Seconds()
			if provider == "mysql" {
				delta = -delta
			}
			if delta < 175 || delta > 185 {
				t.Fatal("clock skew not injected", delta)
			}
			select {
			case <-cancelled:
			case <-ctx.Done():
				t.Fatal("handler not cancelled", ctx.Err())
			}
			// Claim renewal intentionally continues while the handler is running.
			// Let the cancelled handler return and wait for finalization/renewers
			// to stop before requiring recovery of the abandoned claim.
			t.Log("handler cancellation observed; releasing handler")
			unblock()
			if err := m.Shutdown(ctx); err != nil {
				t.Fatal("shutdown after lease loss", err)
			}
			pageBefore, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
			if err != nil || len(pageBefore.Items) != 1 || pageBefore.Items[0].State != store.ExecutionRunning {
				t.Fatal("unexpected finalization before recovery", pageBefore, err)
			}
			t.Log("handler returned; execution remains running before recovery")
			for {
				n, err := s.RecoverExpired(ctx, ns, 10)
				if err != nil {
					t.Fatal(err)
				}
				if n == 1 {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(100 * time.Millisecond):
				}
			}
			page, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns})
			if err != nil || len(page.Items) != 1 || page.Items[0].State != store.ExecutionLost {
				t.Fatal(page, err)
			}
		})
	}
}
