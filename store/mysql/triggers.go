package mysql

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

const triggerColumns = "id, namespace, job_name, trigger_type, state, dedup_key, config_version, requested_by, target_instance, scheduled_at, available_at, created_at, attempt, claimed_by, claim_token, lease_until"

func scanClaim(row scanner) (store.Claim, error) {
	var c store.Claim
	var scheduled, lease sql.NullTime
	var owner, token sql.NullString
	t := &c.Trigger
	err := row.Scan(&t.ID, &t.Job.Namespace, &t.Job.Name, &t.Type, &t.State, &t.DedupKey, &t.ConfigVersion, &t.RequestedBy, &t.TargetInstance, &scheduled, &t.AvailableAt, &t.CreatedAt, &t.Attempt, &owner, &token, &lease)
	if err != nil {
		return c, dbError(err)
	}
	t.ScheduledAt = scheduled.Time.UTC()
	t.AvailableAt = t.AvailableAt.UTC()
	t.CreatedAt = t.CreatedAt.UTC()
	c.Owner, c.Token, c.LeaseUntil = owner.String, token.String, lease.Time.UTC()
	return c, nil
}

func validateTrigger(t store.Trigger) error {
	if !validID(t.ID) || !validKey(t.Job) || !validID(t.DedupKey) || t.ConfigVersion == 0 || t.Attempt != 0 || (t.State != "" && t.State != store.Pending) || len(t.TargetInstance) > 128 || len(t.RequestedBy) > 256 || !utf8.ValidString(t.RequestedBy) {
		return store.ErrInvalid
	}
	if t.Type == store.Scheduled {
		key, err := store.ScheduledDedupKey(t.Job, t.ScheduledAt)
		if err != nil || key != t.DedupKey {
			return store.ErrInvalid
		}
	} else if t.Type != store.Manual || !t.ScheduledAt.IsZero() || !strings.HasPrefix(t.DedupKey, "m:") {
		return store.ErrInvalid
	}
	return nil
}

func sameRequest(a, b store.Trigger) bool {
	return a.Job == b.Job && a.Type == b.Type && a.ScheduledAt.Equal(b.ScheduledAt) && a.TargetInstance == b.TargetInstance && a.DedupKey == b.DedupKey
}

func (s *Store) Enqueue(ctx context.Context, t store.Trigger) (out store.Trigger, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("enqueue", start, observe.Classify(err)) }()
	}
	if err := validateTrigger(t); err != nil {
		return out, err
	}
	err = s.retryTransaction(ctx, func(tx *sql.Tx) error {
		out = store.Trigger{}
		// Shared admission lock excludes configuration writers, not producers.
		j, err := scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ? FOR SHARE", t.Job.Namespace, t.Job.Name))
		if err != nil {
			return err
		}
		existing, err := scanClaim(tx.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND dedup_key = ?", t.Job.Namespace, t.DedupKey))
		if err == nil {
			if !sameRequest(existing.Trigger, t) {
				return store.ErrConflict
			}
			out = existing.Trigger
			return nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if !j.Enabled {
			return store.ErrJobDisabled
		}
		if j.Version != t.ConfigVersion {
			return store.ErrStaleConfig
		}
		var scheduled interface{}
		if !t.ScheduledAt.IsZero() {
			scheduled = t.ScheduledAt.UTC()
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO cron_triggers (id, namespace, job_name, trigger_type, state, dedup_key, config_version, requested_by, target_instance, scheduled_at, available_at, created_at, attempt) VALUES (?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6), 0) ON DUPLICATE KEY UPDATE id = id", t.ID, t.Job.Namespace, t.Job.Name, t.Type, t.DedupKey, t.ConfigVersion, t.RequestedBy, t.TargetInstance, scheduled)
		if err != nil {
			return dbError(err)
		}
		// A concurrent insert may win either unique constraint. Resolve by
		// namespace/dedup, never by the caller's globally unique ID alone.
		c, err := scanClaim(tx.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND dedup_key = ?", t.Job.Namespace, t.DedupKey))
		if errors.Is(err, store.ErrNotFound) {
			return store.ErrConflict
		}
		if err != nil {
			return err
		}
		if !sameRequest(c.Trigger, t) {
			return store.ErrConflict
		}
		out = c.Trigger
		return nil
	})
	return out, err
}

func (s *Store) GetTrigger(ctx context.Context, namespace, id string) (out store.Trigger, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("get_trigger", start, observe.Classify(err)) }()
	}
	if !validID(namespace) || !validID(id) {
		return store.Trigger{}, store.ErrInvalid
	}
	c, err := scanClaim(s.db.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND id = ?", namespace, id))
	return c.Trigger, err
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func validTTL(ttl time.Duration) bool {
	return ttl >= time.Microsecond && ttl%time.Microsecond == 0
}

func one(result sql.Result, err error) error {
	if err != nil {
		return dbError(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return dbError(err)
	}
	if n != 1 {
		return store.ErrConflict
	}
	return nil
}

var _ store.TriggerStore = (*Store)(nil)
