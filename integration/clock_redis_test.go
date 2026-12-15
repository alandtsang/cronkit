package integration

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	rl "github.com/alandtsang/cronkit/locker/redis"
	redis "github.com/redis/go-redis/v9"
)

func TestClockRedisExpiryBoundary(t *testing.T) {
	addr := os.Getenv("CRONKIT_REDIS_ADDR")
	if addr == "" {
		t.Fatal("CRONKIT_REDIS_ADDR required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	prefix := "cronkit:clock:" + unique(t) + ":"
	l, err := rl.New(client, prefix)
	if err != nil {
		t.Fatal(err)
	}
	key := unique(t)
	defer client.Del(ctx, prefix+key)
	a, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "a", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	// Move only this key's expiration into the past. This is an expiry
	// boundary simulation, not a Redis server clock jump.
	if ok, err := client.PExpireAt(ctx, prefix+key, time.Unix(1, 0)).Result(); err != nil || !ok {
		t.Fatal(ok, err)
	}
	b, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Renew(ctx, time.Minute); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := a.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if token, err := client.Get(ctx, prefix+key).Result(); err != nil || token != b.Token() {
		t.Fatal(token, err)
	}
	if err := b.Release(ctx); err != nil {
		t.Fatal(err)
	}
}
