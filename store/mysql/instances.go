package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

func validateInstance(i store.Instance) error {
	if !validID(i.Namespace) || !validID(i.ID) || len(i.Hostname) > 255 || !utf8.ValidString(i.Hostname) || (i.State != store.Online && i.State != store.Draining) {
		return store.ErrInvalid
	}
	seen := make(map[string]bool, len(i.Jobs))
	for _, name := range i.Jobs {
		if !validID(name) || !utf8.ValidString(name) || seen[name] {
			return store.ErrInvalid
		}
		seen[name] = true
	}
	return nil
}

func instanceJobs(i store.Instance) ([]byte, error) {
	if i.Jobs == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(i.Jobs)
}

func (s *Store) RegisterInstance(ctx context.Context, i store.Instance) (err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("register_instance", start, observe.Classify(err)) }()
	}
	if err := validateInstance(i); err != nil {
		return err
	}
	jobs, err := instanceJobs(i)
	if err != nil {
		return err
	}
	// A duplicate is detected independently of driver affected-row settings.
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, "SELECT id FROM cron_instances WHERE namespace = ? AND id = ? FOR UPDATE", i.Namespace, i.ID).Scan(&id)
		if err == nil {
			return store.ErrConflict
		}
		if err != sql.ErrNoRows {
			return dbError(err)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO cron_instances (namespace, id, hostname, state, jobs, heartbeat_at) VALUES (?, ?, ?, ?, ?, UTC_TIMESTAMP(6))", i.Namespace, i.ID, i.Hostname, i.State, jobs)
		return dbError(err)
	})
}

func (s *Store) Heartbeat(ctx context.Context, i store.Instance) (err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("heartbeat", start, observe.Classify(err)) }()
	}
	if err := validateInstance(i); err != nil {
		return err
	}
	jobs, err := instanceJobs(i)
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var state store.InstanceState
		if err := tx.QueryRowContext(ctx, "SELECT state FROM cron_instances WHERE namespace = ? AND id = ? FOR UPDATE", i.Namespace, i.ID).Scan(&state); err != nil {
			return dbError(err)
		}
		if state == store.Draining && i.State != store.Draining {
			return store.ErrConflict
		}
		_, err := tx.ExecContext(ctx, "UPDATE cron_instances SET hostname = ?, state = ?, jobs = ?, heartbeat_at = UTC_TIMESTAMP(6) WHERE namespace = ? AND id = ?", i.Hostname, i.State, jobs, i.Namespace, i.ID)
		return dbError(err)
	})
}

func (s *Store) ListInstances(ctx context.Context, namespace string) (_ []store.Instance, err error) {
	if s.observer != nil {
		start := time.Now()
		defer func() { s.observer.Record("list_instances", start, observe.Classify(err)) }()
	}
	if !validID(namespace) {
		return nil, store.ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, "SELECT namespace, id, hostname, state, jobs, heartbeat_at FROM cron_instances WHERE namespace = ? ORDER BY id", namespace)
	if err != nil {
		return nil, dbError(err)
	}
	defer rows.Close()
	out := make([]store.Instance, 0)
	for rows.Next() {
		var i store.Instance
		var jobs []byte
		if err := rows.Scan(&i.Namespace, &i.ID, &i.Hostname, &i.State, &jobs, &i.HeartbeatAt); err != nil {
			return nil, dbError(err)
		}
		if err := json.Unmarshal(jobs, &i.Jobs); err != nil {
			return nil, dbError(err)
		}
		i.HeartbeatAt = i.HeartbeatAt.UTC()
		out = append(out, i)
	}
	return out, dbError(rows.Err())
}
