package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

func validateCompletion(c store.Completion) error {
	if !validID(c.Namespace) || !validID(c.TriggerID) || !validID(c.ClaimToken) || len(c.Error) > 65535 || !utf8.ValidString(c.Error) {
		return store.ErrInvalid
	}
	switch c.State {
	case store.Succeeded, store.Failed, store.TimedOut, store.Skipped, store.ExecutionAborted:
	default:
		return store.ErrInvalid
	}
	if c.RetryAfter != nil && (c.State != store.Failed || *c.RetryAfter < 0 || *c.RetryAfter%time.Microsecond != 0) {
		return store.ErrInvalid
	}
	return nil
}

func finishAttempt(ctx context.Context, tx *sql.Tx, t store.Trigger, state store.ExecutionState, message string) error {
	return one(tx.ExecContext(ctx, "UPDATE cron_executions SET state = ?, error = ?, finished_at = UTC_TIMESTAMP(6) WHERE trigger_id = ? AND attempt = ? AND state = 'running'", state, message, t.ID, t.Attempt))
}

func (s *Store) Complete(ctx context.Context, c store.Completion) (err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("complete", start, observe.Classify(err)) }()
	}
	if err := validateCompletion(c); err != nil {
		return err
	}
	return s.retryTransaction(ctx, func(tx *sql.Tx) error {
		claim, err := lockClaim(ctx, tx, c.Namespace, c.TriggerID, c.ClaimToken)
		if err != nil {
			return err
		}
		t := claim.Trigger
		state := store.Completed
		var delay int64
		if c.RetryAfter != nil {
			j, err := scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ? FOR UPDATE", t.Job.Namespace, t.Job.Name))
			if err != nil {
				return err
			}
			if j.Enabled && j.Version == t.ConfigVersion && t.Attempt < j.Retry.MaxAttempts {
				state = store.Pending
				delay = c.RetryAfter.Microseconds()
			}
		}
		if err := one(tx.ExecContext(ctx, "UPDATE cron_triggers SET state = ?, available_at = CASE WHEN ? = 'pending' THEN TIMESTAMPADD(MICROSECOND, ?, UTC_TIMESTAMP(6)) ELSE available_at END, claimed_by = NULL, claim_token = NULL, lease_until = NULL WHERE id = ? AND lease_until > UTC_TIMESTAMP(6)", state, state, delay, t.ID)); err != nil {
			if errors.Is(err, store.ErrConflict) {
				return store.ErrClaimLost
			}
			return err
		}
		return finishAttempt(ctx, tx, t, c.State, c.Error)
	})
}

func (s *Store) CancelPending(ctx context.Context, namespace, id string) (err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("cancel_pending", start, observe.Classify(err)) }()
	}
	if !validID(namespace) || !validID(id) {
		return store.ErrInvalid
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, err := scanClaim(tx.QueryRowContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND id = ? FOR UPDATE", namespace, id))
		if err != nil {
			return err
		}
		if c.Trigger.State == store.Cancelled {
			return nil
		}
		if c.Trigger.State != store.Pending {
			return store.ErrConflict
		}
		return one(tx.ExecContext(ctx, "UPDATE cron_triggers SET state = 'cancelled' WHERE id = ?", id))
	})
}

func (s *Store) RecoverExpired(ctx context.Context, namespace string, limit int) (count int, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("recover_expired", start, observe.Classify(err)) }()
	}
	if !validID(namespace) || limit <= 0 || limit > 1000 {
		return 0, store.ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT "+triggerColumns+" FROM cron_triggers WHERE namespace = ? AND state = 'claimed' AND lease_until <= UTC_TIMESTAMP(6) ORDER BY lease_until, id LIMIT ? FOR UPDATE SKIP LOCKED", namespace, limit)
		if err != nil {
			return dbError(err)
		}
		defer rows.Close()
		var triggers []store.Trigger
		for rows.Next() {
			c, err := scanClaim(rows)
			if err != nil {
				return err
			}
			triggers = append(triggers, c.Trigger)
		}
		if err := rows.Err(); err != nil {
			return dbError(err)
		}
		if err := rows.Close(); err != nil {
			return dbError(err)
		}
		for _, t := range triggers {
			if err := one(tx.ExecContext(ctx, "UPDATE cron_triggers SET state = 'lost', claimed_by = NULL, claim_token = NULL, lease_until = NULL WHERE id = ?", t.ID)); err != nil {
				return err
			}
			if err := finishAttempt(ctx, tx, t, store.ExecutionLost, "claim lease expired"); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
