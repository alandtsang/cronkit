package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
)

func TestLeaseOwnership(t *testing.T) {
	ctx := context.Background()
	l := New()
	o := locker.AcquireOptions{Owner: "test", TTL: time.Minute}
	a, err := l.Acquire(ctx, "job", o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Acquire(ctx, "job", o); !errors.Is(err, locker.ErrHeld) {
		t.Fatal(err)
	}
	if err = a.Renew(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err = a.Release(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := l.Acquire(ctx, "job", o)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err = b.Release(ctx); err != nil {
		t.Fatal(err)
	}
}
