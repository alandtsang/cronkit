package cronkit

import (
	"context"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	"github.com/alandtsang/cronkit/locker/memory"
)

type faultLocker struct {
	locker.Locker
	renewed chan struct{}
	fail    bool
}
type faultLease struct {
	locker.Lease
	renewed chan struct{}
	fail    bool
}

func (l faultLocker) Acquire(ctx context.Context, key string, o locker.AcquireOptions) (locker.Lease, error) {
	lease, err := l.Locker.Acquire(ctx, key, o)
	if err != nil {
		return nil, err
	}
	return faultLease{lease, l.renewed, l.fail}, nil
}
func (l faultLease) Renew(ctx context.Context, ttl time.Duration) error {
	if l.fail {
		return locker.ErrLost
	}
	err := l.Lease.Renew(ctx, ttl)
	if err == nil {
		select {
		case l.renewed <- struct{}{}:
		default:
		}
	}
	return err
}

func TestLeaseRenewalAndSharedLocker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l := faultLocker{Locker: memory.New(), renewed: make(chan struct{}, 1)}
	a, err := NewWithLocking(nil, LockConfig{Locker: l, Namespace: "shared", Owner: "a", TTL: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewWithLocking(nil, LockConfig{Locker: l, Namespace: "shared", Owner: "b", TTL: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(ctx)
	defer b.Shutdown(ctx)
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	for _, m := range []*Manager{a, b} {
		handler := func(ctx context.Context) error { t.Error("second manager entered handler"); return nil }
		if m == a {
			handler = func(ctx context.Context) error {
				close(started)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		if err = m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: handler}); err != nil {
			t.Fatal(err)
		}
		if err = m.Start(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = a.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-l.renewed:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err = b.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	if err = b.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	h := b.ListExecutions()
	if len(h) != 1 || h[0].Status != "skipped" {
		t.Fatalf("history: %+v", h)
	}
}

func TestLeaseLossCancelsHandler(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m, err := NewWithLocking(nil, LockConfig{Locker: faultLocker{Locker: memory.New(), fail: true}, Namespace: "loss", Owner: "a", TTL: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(ctx)
	stopped := make(chan struct{})
	if err = m.Register(JobDefinition{Name: "job", Schedule: "0 0 1 1 *", Enabled: true, Handler: func(ctx context.Context) error { <-ctx.Done(); close(stopped); return ctx.Err() }}); err != nil {
		t.Fatal(err)
	}
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Trigger("job"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err = m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	h := m.ListExecutions()
	if len(h) != 1 || h[0].Status != "lost" {
		t.Fatalf("history: %+v", h)
	}
}
