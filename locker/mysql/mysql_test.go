package mysql

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
)

func TestValidation(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, locker.ErrInvalid) {
		t.Fatal(err)
	}
	l := &Locker{}
	for _, tc := range []struct {
		key string
		o   locker.AcquireOptions
	}{
		{"", locker.AcquireOptions{Owner: "owner", TTL: time.Second}},
		{strings.Repeat("x", 513), locker.AcquireOptions{Owner: "owner", TTL: time.Second}},
		{"key", locker.AcquireOptions{TTL: time.Second}},
		{"key", locker.AcquireOptions{Owner: strings.Repeat("x", 129), TTL: time.Second}},
		{"key", locker.AcquireOptions{Owner: "owner", TTL: time.Nanosecond}},
	} {
		if _, err := l.Acquire(context.Background(), tc.key, tc.o); !errors.Is(err, locker.ErrInvalid) {
			t.Fatalf("accepted invalid request: %+v", tc)
		}
	}
	if !validAcquire("key", locker.AcquireOptions{Owner: "owner", TTL: time.Second}) {
		t.Fatal("rejected valid request")
	}
}

func TestLeaseMetadata(t *testing.T) {
	a, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := newToken()
	if err != nil || a == b || len(a) != 32 {
		t.Fatal("invalid token")
	}
	var l locker.FencedLease = &lease{key: "key", token: a, fence: 42}
	if l.Key() != "key" || l.Token() != a || l.FencingToken() != 42 {
		t.Fatal("incorrect metadata")
	}
	if err := l.Renew(context.Background(), 0); !errors.Is(err, locker.ErrInvalid) {
		t.Fatal(err)
	}
}
