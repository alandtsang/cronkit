package redis

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	goredis "github.com/redis/go-redis/v9"
)

type fakeClient struct {
	acquired bool
	err      error
	result   int64
	key      string
	token    string
	ttl      time.Duration
	script   string
	args     []interface{}
}

func (f *fakeClient) SetNX(ctx context.Context, key string, value interface{}, ttl time.Duration) *goredis.BoolCmd {
	f.key, f.token, f.ttl = key, value.(string), ttl
	cmd := goredis.NewBoolCmd(ctx)
	cmd.SetVal(f.acquired)
	cmd.SetErr(f.err)
	return cmd
}

func (f *fakeClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) *goredis.Cmd {
	f.script, f.key, f.args = script, keys[0], args
	cmd := goredis.NewCmd(ctx)
	cmd.SetVal(f.result)
	cmd.SetErr(f.err)
	return cmd
}

func TestAcquire(t *testing.T) {
	ctx := context.Background()
	f := &fakeClient{acquired: true}
	l, err := New(f, "locks:")
	if err != nil {
		t.Fatal(err)
	}
	o := locker.AcquireOptions{Owner: "worker", TTL: time.Second}
	a, err := l.Acquire(ctx, "job", o)
	if err != nil {
		t.Fatal(err)
	}
	if a.Key() != "job" || a.Token() != f.token || len(a.Token()) != 32 || f.key != "locks:job" || f.ttl != o.TTL {
		t.Fatal("invalid acquisition")
	}
	b, err := l.Acquire(ctx, "job", o)
	if err != nil || a.Token() == b.Token() {
		t.Fatal("token reuse")
	}
	f.acquired = false
	if _, err := l.Acquire(ctx, "job", o); !errors.Is(err, locker.ErrHeld) {
		t.Fatal(err)
	}
	f.err = errors.New("network")
	if _, err := l.Acquire(ctx, "job", o); !errors.Is(err, f.err) {
		t.Fatal(err)
	}
}

func TestLeaseOperations(t *testing.T) {
	ctx := context.Background()
	f := &fakeClient{result: 1}
	l := &lease{client: f, key: "job", redisKey: "locks:job", token: "token"}
	if err := l.Renew(ctx, time.Second); err != nil {
		t.Fatal(err)
	}
	if f.script != renewScript || f.key != "locks:job" || len(f.args) != 2 || f.args[0] != "token" || f.args[1] != int64(1000) {
		t.Fatal("invalid renewal arguments")
	}
	if err := l.Release(ctx); err != nil || f.script != releaseScript || len(f.args) != 1 || f.args[0] != "token" {
		t.Fatal("invalid release")
	}
	f.result = 0
	if err := l.Renew(ctx, time.Second); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := l.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	f.err = errors.New("network")
	if err := l.Release(ctx); !errors.Is(err, f.err) {
		t.Fatal(err)
	}
}

func TestValidation(t *testing.T) {
	if _, err := New(nil, "locks:"); !errors.Is(err, locker.ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := New(&fakeClient{}, ""); !errors.Is(err, locker.ErrInvalid) {
		t.Fatal(err)
	}
	l := &Locker{}
	for _, ttl := range []time.Duration{0, -time.Second, time.Nanosecond, time.Millisecond + time.Nanosecond} {
		if _, err := l.Acquire(context.Background(), "job", locker.AcquireOptions{Owner: "worker", TTL: ttl}); !errors.Is(err, locker.ErrInvalid) {
			t.Fatal(err)
		}
		if err := (&lease{}).Renew(context.Background(), ttl); !errors.Is(err, locker.ErrInvalid) {
			t.Fatal(err)
		}
	}
}
