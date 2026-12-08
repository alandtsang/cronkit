package integration

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/locker"
	rl "github.com/alandtsang/cronkit/locker/redis"
	"github.com/alandtsang/cronkit/store"
	redis "github.com/redis/go-redis/v9"
)

func TestRedisClientLossAndLongRenewal(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		name := "renewal"
		if disconnect {
			name = "client-close"
		}
		t.Run(name, func(t *testing.T) {
			_, s := database(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			addr := os.Getenv("CRONKIT_REDIS_ADDR")
			if addr == "" {
				t.Fatal("CRONKIT_REDIS_ADDR required")
			}
			client := redis.NewClient(&redis.Options{Addr: addr})
			defer client.Close()
			if err := client.Ping(ctx).Err(); err != nil {
				t.Fatal(err)
			}
			prefix := "cronkit:test:" + unique(t) + ":"
			l, err := rl.New(client, prefix)
			if err != nil {
				t.Fatal(err)
			}
			ns := unique(t)
			started := make(chan struct{})
			release := make(chan struct{})
			cancelled := make(chan struct{})
			m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t), Workers: 1, PollInterval: 25 * time.Millisecond, LeaseTTL: 3 * time.Second, RecoveryInterval: 100 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			if err = m.Register(ctx, cronkit.JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(c context.Context) error {
				close(started)
				select {
				case <-c.Done():
					close(cancelled)
					return c.Err()
				case <-release:
					return nil
				}
			}}); err != nil {
				t.Fatal(err)
			}
			if err = m.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer func() {
				c, stop := context.WithTimeout(context.Background(), 10*time.Second)
				defer stop()
				if err := m.Shutdown(c); err != nil {
					t.Error(err)
				}
			}()
			tr, err := m.Trigger(ctx, "job", "request")
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if disconnect {
				if err := client.Close(); err != nil {
					t.Fatal(err)
				}
				select {
				case <-cancelled:
				case <-ctx.Done():
					t.Fatal("handler not cancelled")
				}
			} else {
				// Wait longer than the original lease TTL, then inspect the actual Redis key.
				select {
				case <-time.After(4 * time.Second):
				case <-cancelled:
					t.Fatal("unexpected cancellation")
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				keys, err := client.Keys(ctx, prefix+"*").Result()
				if err != nil || len(keys) != 1 {
					t.Fatal(keys, err)
				}
				other, err := rl.New(client, prefix)
				if err != nil {
					t.Fatal(err)
				}
				lease, err := other.Acquire(ctx, keys[0][len(prefix):], locker.AcquireOptions{Owner: "competitor", TTL: 3 * time.Second})
				if !errors.Is(err, locker.ErrHeld) {
					if lease != nil {
						_ = lease.Release(ctx)
					}
					t.Fatal("competitor acquired or unexpected error", err)
				}
				close(release)
			}
			want := store.Completed
			if disconnect {
				want = store.Lost
			}
			for {
				got, err := s.GetTrigger(ctx, ns, tr.ID)
				if err != nil {
					t.Fatal(err)
				}
				if got.State == want {
					p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns, TriggerID: tr.ID})
					state := store.Succeeded
					if disconnect {
						state = store.ExecutionLost
					}
					if err != nil || len(p.Items) != 1 || p.Items[0].State != state {
						t.Fatal(p, err)
					}
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("unexpected trigger state", got.State)
				case <-time.After(50 * time.Millisecond):
				}
			}
		})
	}
}

// The child claims a real persisted trigger and exits without completing it.
func TestAbandonedClaimChild(t *testing.T) {
	ns := os.Getenv("CRONKIT_TEST_CHILD_NAMESPACE")
	if ns == "" {
		t.Skip("subprocess helper")
	}
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id := unique(t)
	if err := s.RegisterInstance(ctx, store.Instance{Namespace: ns, ID: id, State: store.Online, Jobs: []string{"job"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, store.ClaimRequest{Namespace: ns, InstanceID: id, Jobs: []string{"job"}, TTL: 2 * time.Second}); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestProcessExitRecovery(t *testing.T) {
	_, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	ns := unique(t)
	j := createJob(t, ctx, s, ns)
	key, err := store.ManualDedupKey(j.Key, "exit")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := s.Enqueue(ctx, store.Trigger{ID: unique(t), Job: j.Key, Type: store.Manual, DedupKey: key, ConfigVersion: j.Version})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAbandonedClaimChild$")
	cmd.Env = append(os.Environ(), "CRONKIT_TEST_CHILD_NAMESPACE="+ns)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v: %s", err, out)
	}
	for {
		if _, err := s.RecoverExpired(ctx, ns, 100); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetTrigger(ctx, ns, tr.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.State == store.Lost {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(got.State)
		case <-time.After(50 * time.Millisecond):
		}
	}
	p, err := s.ListExecutions(ctx, store.ExecutionQuery{Namespace: ns, TriggerID: tr.ID})
	if err != nil || len(p.Items) != 1 || p.Items[0].State != store.ExecutionLost {
		t.Fatal(p, err)
	}
}
