package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/locker"
	rl "github.com/alandtsang/cronkit/locker/redis"
	"github.com/alandtsang/cronkit/store"
	redis "github.com/redis/go-redis/v9"
)

func TestProviderClockFault(t *testing.T) {
	root := os.Getenv("CRONKIT_CLOCKFAULT_DIR")
	if root == "" {
		t.Skip("requires isolated provider clock harness")
	}
	set := func(provider string, seconds int) {
		t.Helper()
		p := filepath.Join(root, provider, "offset")
		if err := os.WriteFile(p+".tmp", []byte(strconv.Itoa(seconds)), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(p+".tmp", p); err != nil {
			t.Fatal(err)
		}
	}
	defer set("mysql", 0)
	defer set("redis", 0)
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("CRONKIT_REDIS_ADDR")})
	defer client.Close()
	check := func(mysqlOffset, redisOffset int) {
		t.Helper()
		var sqlNow time.Time
		if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&sqlNow); err != nil {
			t.Fatal(err)
		}
		redisNow, err := client.Time(ctx).Result()
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range []struct {
			got  time.Time
			want int
		}{{sqlNow, mysqlOffset}, {redisNow, redisOffset}} {
			d := v.got.Sub(time.Now()).Seconds() - float64(v.want)
			if d < -5 || d > 5 {
				t.Fatal("provider clock injection ineffective", v.got, v.want, d)
			}
		}
		t.Logf("PROVIDER_CLOCK mysql=%s redis=%s expected=%d/%d", sqlNow, redisNow, mysqlOffset, redisOffset)
	}
	check(0, 0)
	j := createJob(t, ctx, s, unique(t))
	i := store.Instance{Namespace: j.Key.Namespace, ID: unique(t), State: store.Online, Jobs: []string{j.Key.Name}}
	if err := s.RegisterInstance(ctx, i); err != nil {
		t.Fatal(err)
	}
	id := unique(t)
	if _, err := s.Enqueue(ctx, store.Trigger{ID: id, Job: j.Key, Type: store.Manual, DedupKey: "m:" + id, ConfigVersion: j.Version}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Claim(ctx, store.ClaimRequest{Namespace: i.Namespace, InstanceID: i.ID, Jobs: i.Jobs, TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	l, err := rl.New(client, "clockfault:"+unique(t)+":")
	if err != nil {
		t.Fatal(err)
	}
	key := unique(t)
	a, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "a", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	set("mysql", -120)
	check(-120, 0)
	if _, err := s.RenewClaim(ctx, i.Namespace, id, c.Token, time.Minute); err != nil {
		t.Fatal(err)
	}
	set("redis", -120)
	check(-120, -120)
	if _, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute}); !errors.Is(err, locker.ErrHeld) {
		t.Fatal(err)
	}
	set("redis", 180)
	check(-120, 180)
	b, err := l.Acquire(ctx, key, locker.AcquireOptions{Owner: "b", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Release(ctx); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	set("mysql", 180)
	check(180, 180)
	if n, err := s.RecoverExpired(ctx, i.Namespace, 10); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	set("mysql", -120)
	set("redis", -120)
	check(-120, -120)
	if err := s.Complete(ctx, store.Completion{Namespace: i.Namespace, TriggerID: id, ClaimToken: c.Token, State: store.Succeeded}); !errors.Is(err, store.ErrClaimLost) {
		t.Fatal(err)
	}
	if err := a.Renew(ctx, time.Minute); !errors.Is(err, locker.ErrLost) {
		t.Fatal(err)
	}
	if err := b.Release(ctx); err != nil {
		t.Fatal(err)
	}
}
