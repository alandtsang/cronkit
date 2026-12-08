package memory

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/alandtsang/cronkit/locker"
)

type Locker struct {
	mu      sync.Mutex
	seq     uint64
	entries map[string]entry
}
type entry struct {
	token   string
	expires time.Time
}
type lease struct {
	parent     *Locker
	key, token string
}

func New() *Locker { return &Locker{entries: make(map[string]entry)} }
func (l *Locker) Acquire(ctx context.Context, key string, o locker.AcquireOptions) (locker.Lease, error) {
	if key == "" || o.Owner == "" || o.TTL <= 0 {
		return nil, locker.ErrInvalid
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	if e, ok := l.entries[key]; ok && now.Before(e.expires) {
		return nil, locker.ErrHeld
	}
	l.seq++
	token := strconv.FormatUint(l.seq, 10)
	l.entries[key] = entry{token: token, expires: now.Add(o.TTL)}
	return &lease{parent: l, key: key, token: token}, nil
}
func (l *lease) Key() string   { return l.key }
func (l *lease) Token() string { return l.token }
func (l *lease) Renew(ctx context.Context, ttl time.Duration) error {
	if ttl <= 0 {
		return locker.ErrInvalid
	}
	p := l.parent
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	e, ok := p.entries[l.key]
	now := time.Now()
	if !ok || e.token != l.token || !now.Before(e.expires) {
		return locker.ErrLost
	}
	e.expires = now.Add(ttl)
	p.entries[l.key] = e
	return nil
}
func (l *lease) Release(ctx context.Context) error {
	p := l.parent
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	e, ok := p.entries[l.key]
	if !ok || e.token != l.token || !time.Now().Before(e.expires) {
		return locker.ErrLost
	}
	delete(p.entries, l.key)
	return nil
}

var _ locker.Locker = (*Locker)(nil)
