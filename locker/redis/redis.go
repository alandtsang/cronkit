// Package redis implements single-key Redis leases.
package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/alandtsang/cronkit/locker"
	goredis "github.com/redis/go-redis/v9"
)

// Client is the subset of go-redis used by the locker.
type Client interface {
	SetNX(context.Context, string, interface{}, time.Duration) *goredis.BoolCmd
	Eval(context.Context, string, []string, ...interface{}) *goredis.Cmd
}

type Locker struct {
	client Client
	prefix string
}

// New uses a caller-owned client. Prefix must be reserved for lock keys.
func New(client Client, prefix string) (*Locker, error) {
	if client == nil || prefix == "" {
		return nil, locker.ErrInvalid
	}
	return &Locker{client: client, prefix: prefix}, nil
}

const renewScript = `if redis.call('GET', KEYS[1]) ~= ARGV[1] then
  return 0
end
local remaining = redis.call('PTTL', KEYS[1])
if remaining < 0 then
  return 0
end
local ttl = tonumber(ARGV[2])
if remaining < ttl then
  return redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return 1`

const releaseScript = `if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0`

func validTTL(ttl time.Duration) bool {
	return ttl >= time.Millisecond && ttl%time.Millisecond == 0
}

func newToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (l *Locker) Acquire(ctx context.Context, key string, o locker.AcquireOptions) (locker.Lease, error) {
	if key == "" || o.Owner == "" || !validTTL(o.TTL) {
		return nil, locker.ErrInvalid
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	start := time.Now()
	ok, err := l.client.SetNX(ctx, l.prefix+key, token, o.TTL).Result()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, locker.ErrHeld
	}
	// Never report an acquisition whose entire TTL has already elapsed.
	if time.Since(start) >= o.TTL || ctx.Err() != nil {
		return nil, locker.ErrLost
	}
	return &lease{client: l.client, key: key, redisKey: l.prefix + key, token: token}, nil
}

type lease struct {
	client   Client
	key      string
	redisKey string
	token    string
}

func (l *lease) Key() string   { return l.key }
func (l *lease) Token() string { return l.token }

func (l *lease) mutate(ctx context.Context, script string, args ...interface{}) error {
	n, err := l.client.Eval(ctx, script, []string{l.redisKey}, args...).Int64()
	if err != nil {
		return err
	}
	if n != 1 {
		return locker.ErrLost
	}
	return nil
}

func (l *lease) Renew(ctx context.Context, ttl time.Duration) error {
	if !validTTL(ttl) {
		return locker.ErrInvalid
	}
	start := time.Now()
	if err := l.mutate(ctx, renewScript, l.token, ttl.Milliseconds()); err != nil {
		return err
	}
	if time.Since(start) >= ttl || ctx.Err() != nil {
		return locker.ErrLost
	}
	return nil
}

func (l *lease) Release(ctx context.Context) error {
	return l.mutate(ctx, releaseScript, l.token)
}

var _ Client = (*goredis.Client)(nil)
var _ Client = (*goredis.ClusterClient)(nil)
var _ locker.Locker = (*Locker)(nil)
var _ locker.Lease = (*lease)(nil)
