// Package mysql implements database-backed leases using cron_locks.
package mysql

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"time"

	"github.com/alandtsang/cronkit/locker"
)

// Locker uses a caller-owned pool. Apply store/mysql.Migrate before use.
type Locker struct {
	db *sql.DB
}

func New(db *sql.DB) (*Locker, error) {
	if db == nil {
		return nil, locker.ErrInvalid
	}
	return &Locker{db: db}, nil
}

func validTTL(ttl time.Duration) bool {
	return ttl >= time.Microsecond && ttl%time.Microsecond == 0
}

func validAcquire(key string, o locker.AcquireOptions) bool {
	return len(key) > 0 && len(key) <= 512 && len(o.Owner) > 0 && len(o.Owner) <= 128 && validTTL(o.TTL)
}

func newToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

type lease struct {
	db    *sql.DB
	key   string
	token string
	fence uint64
}

func (l *lease) Key() string          { return l.key }
func (l *lease) Token() string        { return l.token }
func (l *lease) FencingToken() uint64 { return l.fence }

func (l *Locker) Acquire(ctx context.Context, key string, o locker.AcquireOptions) (locker.Lease, error) {
	if !validAcquire(key, o) {
		return nil, locker.ErrInvalid
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Keep a permanent row per key so release cannot reset the epoch.
	// A new row starts expired, with epoch zero.
	_, err = tx.ExecContext(ctx, "INSERT INTO cron_locks (lock_key, owner, token, fencing_token, expires_at, created_at, updated_at) VALUES (?, '', '', 0, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)) ON DUPLICATE KEY UPDATE fencing_token = fencing_token", key)
	if err != nil {
		return nil, err
	}
	var fence uint64
	var expires, now time.Time
	if err := tx.QueryRowContext(ctx, "SELECT fencing_token, expires_at FROM cron_locks WHERE lock_key = ? FOR UPDATE", key).Scan(&fence, &expires); err != nil {
		return nil, err
	}
	// Read database time after obtaining the row lock.
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now); err != nil {
		return nil, err
	}
	if expires.After(now) {
		return nil, locker.ErrHeld
	}
	if fence == math.MaxUint64 {
		return nil, fmt.Errorf("cronkit/mysql locker: fencing token exhausted")
	}
	// Increment in SQL to avoid driver restrictions on uint64 parameters.
	_, err = tx.ExecContext(ctx, "UPDATE cron_locks SET owner = ?, token = ?, fencing_token = fencing_token + 1, expires_at = TIMESTAMPADD(MICROSECOND, ?, UTC_TIMESTAMP(6)), updated_at = UTC_TIMESTAMP(6) WHERE lock_key = ?", o.Owner, token, o.TTL.Microseconds(), key)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &lease{db: l.db, key: key, token: token, fence: fence + 1}, nil
}

// mutate locks the row before evaluating expiry. MySQL statement timestamps
// are fixed at statement start, so a single UPDATE could otherwise evaluate
// time before a long row-lock wait.
func (l *lease) mutate(ctx context.Context, ttl time.Duration, release bool) error {
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var token string
	var expires, now time.Time
	err = tx.QueryRowContext(ctx, "SELECT token, expires_at FROM cron_locks WHERE lock_key = ? FOR UPDATE", l.key).Scan(&token, &expires)
	if err == sql.ErrNoRows {
		return locker.ErrLost
	}
	if err != nil {
		return err
	}
	if token != l.token {
		return locker.ErrLost
	}
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now); err != nil {
		return err
	}
	if !expires.After(now) {
		return locker.ErrLost
	}
	var result sql.Result
	if release {
		result, err = tx.ExecContext(ctx, "UPDATE cron_locks SET owner = '', token = '', expires_at = UTC_TIMESTAMP(6), updated_at = UTC_TIMESTAMP(6) WHERE lock_key = ? AND token = ? AND expires_at > UTC_TIMESTAMP(6)", l.key, l.token)
	} else {
		result, err = tx.ExecContext(ctx, "UPDATE cron_locks SET expires_at = GREATEST(TIMESTAMPADD(MICROSECOND, ?, UTC_TIMESTAMP(6)), TIMESTAMPADD(MICROSECOND, 1, expires_at)), updated_at = UTC_TIMESTAMP(6) WHERE lock_key = ? AND token = ? AND expires_at > UTC_TIMESTAMP(6)", ttl.Microseconds(), l.key, l.token)
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return locker.ErrLost
	}
	return tx.Commit()
}

func (l *lease) Renew(ctx context.Context, ttl time.Duration) error {
	if !validTTL(ttl) {
		return locker.ErrInvalid
	}
	return l.mutate(ctx, ttl, false)
}

func (l *lease) Release(ctx context.Context) error {
	return l.mutate(ctx, 0, true)
}

var _ locker.Locker = (*Locker)(nil)
var _ locker.FencedLease = (*lease)(nil)
