package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
	"github.com/robfig/cron/v3"
)

const jobColumns = "namespace, job_name, schedule, timezone, enabled, version, timeout_ns, concurrency_policy, retry_config, created_at, updated_at"

func validateJob(j store.JobConfig) error {
	if !validKey(j.Key) || len(j.Schedule) > 512 || len(j.Timezone) > 128 || !utf8.ValidString(j.Schedule) || !utf8.ValidString(j.Timezone) || j.Timeout < 0 {
		return store.ErrInvalid
	}
	switch j.Concurrency {
	case store.Forbid, store.Allow, store.Queue:
	default:
		return store.ErrInvalid
	}
	r := j.Retry
	if r.MaxAttempts < 0 || r.MaxAttempts > math.MaxInt32 || r.InitialBackoff < 0 || r.MaxBackoff < 0 || r.Jitter < 0 || r.Jitter > 1 || math.IsNaN(r.Jitter) || (r.MaxAttempts > 1 && r.InitialBackoff == 0) || (r.MaxBackoff > 0 && r.MaxBackoff < r.InitialBackoff) {
		return store.ErrInvalid
	}
	spec := j.Schedule
	if j.Timezone != "" {
		if _, err := time.LoadLocation(j.Timezone); err != nil {
			return store.ErrInvalid
		}
		spec = "CRON_TZ=" + j.Timezone + " " + spec
	}
	if _, err := cron.ParseStandard(spec); err != nil {
		return store.ErrInvalid
	}
	return nil
}

func scanJob(row scanner) (store.JobConfig, error) {
	var j store.JobConfig
	var retry []byte
	var timeout int64
	err := row.Scan(&j.Key.Namespace, &j.Key.Name, &j.Schedule, &j.Timezone, &j.Enabled, &j.Version, &timeout, &j.Concurrency, &retry, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		return j, dbError(err)
	}
	j.Timeout = time.Duration(timeout)
	j.CreatedAt = j.CreatedAt.UTC()
	j.UpdatedAt = j.UpdatedAt.UTC()
	if err := json.Unmarshal(retry, &j.Retry); err != nil {
		return j, dbError(err)
	}
	return j, nil
}

func (s *Store) CreateJob(ctx context.Context, j store.JobConfig) (out store.JobConfig, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("create_job", start, observe.Classify(err)) }()
	}
	if err := validateJob(j); err != nil {
		return out, err
	}
	retry, err := json.Marshal(j.Retry)
	if err != nil {
		return out, err
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO cron_jobs ("+jobColumns+") VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)) ON DUPLICATE KEY UPDATE version = version", j.Key.Namespace, j.Key.Name, j.Schedule, j.Timezone, j.Enabled, int64(j.Timeout), j.Concurrency, retry)
		if err != nil {
			return dbError(err)
		}
		out, err = scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ?", j.Key.Namespace, j.Key.Name))
		return err
	})
	return out, err
}

func (s *Store) GetJob(ctx context.Context, key store.JobKey) (_ store.JobConfig, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("get_job", start, observe.Classify(err)) }()
	}
	if !validKey(key) {
		return store.JobConfig{}, store.ErrInvalid
	}
	return scanJob(s.db.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ?", key.Namespace, key.Name))
}

func (s *Store) UpdateJob(ctx context.Context, j store.JobConfig, expectedVersion uint64) (out store.JobConfig, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("update_job", start, observe.Classify(err)) }()
	}
	if err := validateJob(j); err != nil {
		return out, err
	}
	if expectedVersion == 0 || expectedVersion == math.MaxUint64 {
		return out, store.ErrInvalid
	}
	retry, err := json.Marshal(j.Retry)
	if err != nil {
		return out, err
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		current, err := scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ? FOR UPDATE", j.Key.Namespace, j.Key.Name))
		if err != nil {
			return err
		}
		if current.Version != expectedVersion {
			return store.ErrConflict
		}
		_, err = tx.ExecContext(ctx, "UPDATE cron_jobs SET schedule = ?, timezone = ?, enabled = ?, version = version + 1, timeout_ns = ?, concurrency_policy = ?, retry_config = ?, updated_at = UTC_TIMESTAMP(6) WHERE namespace = ? AND job_name = ? AND version = ?", j.Schedule, j.Timezone, j.Enabled, int64(j.Timeout), j.Concurrency, retry, j.Key.Namespace, j.Key.Name, expectedVersion)
		if err != nil {
			return dbError(err)
		}
		out, err = scanJob(tx.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? AND job_name = ?", j.Key.Namespace, j.Key.Name))
		return err
	})
	return out, err
}

func (s *Store) ListJobs(ctx context.Context, namespace string) (_ []store.JobConfig, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("list_jobs", start, observe.Classify(err)) }()
	}
	if !validID(namespace) {
		return nil, store.ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+jobColumns+" FROM cron_jobs WHERE namespace = ? ORDER BY job_name", namespace)
	if err != nil {
		return nil, dbError(err)
	}
	defer rows.Close()
	out := make([]store.JobConfig, 0)
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, dbError(rows.Err())
}
