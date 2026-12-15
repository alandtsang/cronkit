package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

func (s *Store) Claim(ctx context.Context, req store.ClaimRequest) (out store.Claim, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("claim", start, observe.Classify(err)) }()
	}
	if !validID(req.Namespace) || !validID(req.InstanceID) || !validTTL(req.TTL) || len(req.Jobs) > 1000 {
		return out, store.ErrInvalid
	}
	if len(req.Jobs) == 0 {
		return out, store.ErrNoWork
	}
	args := []interface{}{req.Namespace, req.InstanceID}
	for _, name := range req.Jobs {
		if !validID(name) {
			return out, store.ErrInvalid
		}
		args = append(args, name)
	}
	token, err := randomID()
	if err != nil {
		return out, err
	}
	id, err := randomID()
	if err != nil {
		return out, err
	}
	noWork := false
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		var state store.InstanceState
		if err := tx.QueryRowContext(ctx, "SELECT state FROM cron_instances WHERE namespace = ? AND id = ? FOR UPDATE", req.Namespace, req.InstanceID).Scan(&state); err != nil {
			return dbError(err)
		}
		if state != store.Online {
			return store.ErrNoWork
		}
		query := "SELECT " + triggerColumns + " FROM cron_triggers WHERE namespace = ? AND state = 'pending' AND available_at <= UTC_TIMESTAMP(6) AND (target_instance = '' OR target_instance = ?) AND job_name IN (" + strings.TrimSuffix(strings.Repeat("?,", len(req.Jobs)), ",") + ") ORDER BY available_at, id LIMIT 1 FOR UPDATE SKIP LOCKED"
		c, err := scanClaim(tx.QueryRowContext(ctx, query, args...))
		if errors.Is(err, store.ErrNotFound) {
			return store.ErrNoWork
		}
		if err != nil {
			return err
		}
		t := c.Trigger
		j, err := scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ? FOR UPDATE", t.Job.Namespace, t.Job.Name))
		if err != nil {
			return err
		}
		if !j.Enabled || j.Version != t.ConfigVersion {
			if err := one(tx.ExecContext(ctx, "UPDATE cron_triggers SET state = 'cancelled' WHERE id = ?", t.ID)); err != nil {
				return err
			}
			noWork = true
			return nil
		}
		if err := one(tx.ExecContext(ctx, "UPDATE cron_triggers SET state = 'claimed', attempt = attempt + 1, claimed_by = ?, claim_token = ?, lease_until = TIMESTAMPADD(MICROSECOND, ?, UTC_TIMESTAMP(6)) WHERE id = ?", req.InstanceID, token, req.TTL.Microseconds(), t.ID)); err != nil {
			return err
		}
		out, err = scanClaim(tx.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE id = ?", t.ID))
		if err != nil {
			return err
		}
		if err := one(tx.ExecContext(ctx, "INSERT INTO cron_executions (id, trigger_id, namespace, job_name, attempt, config_version, instance_id, state, started_at, error) VALUES (?, ?, ?, ?, ?, ?, ?, 'running', UTC_TIMESTAMP(6), '')", id, t.ID, t.Job.Namespace, t.Job.Name, out.Trigger.Attempt, t.ConfigVersion, req.InstanceID)); err != nil {
			return err
		}
		e := store.Execution{ID: id, TriggerID: t.ID, Job: t.Job, Attempt: out.Trigger.Attempt, ConfigVersion: t.ConfigVersion, InstanceID: req.InstanceID, State: store.Running}
		if err := tx.QueryRowContext(ctx, "SELECT started_at FROM cron_executions WHERE id = ?", id).Scan(&e.StartedAt); err != nil {
			return dbError(err)
		}
		e.StartedAt = e.StartedAt.UTC()
		out.Execution = e
		return nil
	})
	if err == nil && noWork {
		err = store.ErrNoWork
	}
	return out, err
}

func lockClaim(ctx context.Context, tx *sql.Tx, namespace, id, token string) (store.Claim, error) {
	c, err := scanClaim(tx.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND id = ? FOR UPDATE", namespace, id))
	if errors.Is(err, store.ErrNotFound) {
		return c, store.ErrClaimLost
	}
	if err != nil {
		return c, err
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now); err != nil {
		return c, dbError(err)
	}
	if c.Trigger.State != store.Claimed || c.Token != token || !c.LeaseUntil.After(now) {
		return c, store.ErrClaimLost
	}
	return c, nil
}

func (s *Store) RenewClaim(ctx context.Context, namespace, id, token string, ttl time.Duration) (until time.Time, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("renew_claim", start, observe.Classify(err)) }()
	}
	if !validID(namespace) || !validID(id) || !validID(token) || !validTTL(ttl) {
		return until, store.ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := lockClaim(ctx, tx, namespace, id, token); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE cron_triggers SET lease_until = GREATEST(TIMESTAMPADD(MICROSECOND, ?, UTC_TIMESTAMP(6)), TIMESTAMPADD(MICROSECOND, 1, lease_until)) WHERE id = ? AND lease_until > UTC_TIMESTAMP(6)", ttl.Microseconds(), id)
		if err := one(result, err); err != nil {
			if errors.Is(err, store.ErrConflict) {
				return store.ErrClaimLost
			}
			return err
		}
		return dbError(tx.QueryRowContext(ctx, "SELECT lease_until FROM cron_triggers WHERE id = ?", id).Scan(&until))
	})
	return until.UTC(), err
}
