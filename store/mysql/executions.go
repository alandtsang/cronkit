package mysql

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/alandtsang/cronkit/store"
)

const executionColumns = "id, trigger_id, namespace, job_name, attempt, config_version, instance_id, state, started_at, finished_at, error"

type executionCursor struct {
	Version   int       `json:"v"`
	Namespace []byte    `json:"ns"`
	JobName   []byte    `json:"job"`
	TriggerID []byte    `json:"trigger"`
	StartedAt time.Time `json:"at"`
	ID        []byte    `json:"id"`
}

func encodeCursor(q store.ExecutionQuery, e store.Execution) (string, error) {
	data, err := json.Marshal(executionCursor{1, []byte(q.Namespace), []byte(q.JobName), []byte(q.TriggerID), e.StartedAt.UTC(), []byte(e.ID)})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor(q store.ExecutionQuery) (executionCursor, error) {
	var c executionCursor
	if len(q.After) > 4096 {
		return c, store.ErrInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(q.After)
	if err != nil || json.Unmarshal(data, &c) != nil {
		return c, store.ErrInvalid
	}
	if c.Version != 1 || string(c.Namespace) != q.Namespace || string(c.JobName) != q.JobName || string(c.TriggerID) != q.TriggerID || !validID(string(c.ID)) || c.StartedAt.IsZero() || c.StartedAt.Year() < 1000 || c.StartedAt.Year() > 9999 || c.StartedAt.Nanosecond()%1000 != 0 {
		return c, store.ErrInvalid
	}
	c.StartedAt = c.StartedAt.UTC()
	return c, nil
}

func scanExecution(row scanner) (store.Execution, error) {
	var e store.Execution
	var finished sql.NullTime
	err := row.Scan(&e.ID, &e.TriggerID, &e.Job.Namespace, &e.Job.Name, &e.Attempt, &e.ConfigVersion, &e.InstanceID, &e.State, &e.StartedAt, &finished, &e.Error)
	if err != nil {
		return e, dbError(err)
	}
	e.StartedAt = e.StartedAt.UTC()
	if finished.Valid {
		e.FinishedAt = finished.Time.UTC()
	}
	return e, nil
}

func (s *Store) GetExecution(ctx context.Context, namespace, id string) (store.Execution, error) {
	if !validID(namespace) || !validID(id) {
		return store.Execution{}, store.ErrInvalid
	}
	return scanExecution(s.db.QueryRowContext(ctx, "SELECT "+executionColumns+" FROM cron_executions WHERE namespace = ? AND id = ?", namespace, id))
}

func executionQuery(q store.ExecutionQuery) (string, []interface{}, int, error) {
	if !validID(q.Namespace) || len(q.JobName) > 128 || len(q.TriggerID) > 128 || q.Limit < 0 || q.Limit > 1000 {
		return "", nil, 0, store.ErrInvalid
	}
	limit := q.Limit
	if limit == 0 {
		limit = 100
	}
	query := "SELECT " + executionColumns + " FROM cron_executions WHERE namespace = ?"
	args := []interface{}{q.Namespace}
	if q.JobName != "" {
		query += " AND job_name = ?"
		args = append(args, q.JobName)
	}
	if q.TriggerID != "" {
		query += " AND trigger_id = ?"
		args = append(args, q.TriggerID)
	}
	if q.After != "" {
		c, err := decodeCursor(q)
		if err != nil {
			return "", nil, 0, err
		}
		query += " AND (started_at < ? OR (started_at = ? AND id < ?))"
		args = append(args, c.StartedAt, c.StartedAt, c.ID)
	}
	query += " ORDER BY started_at DESC, id DESC LIMIT ?"
	args = append(args, limit+1)
	return query, args, limit, nil
}

func (s *Store) ListExecutions(ctx context.Context, q store.ExecutionQuery) (store.ExecutionPage, error) {
	query, args, limit, err := executionQuery(q)
	if err != nil {
		return store.ExecutionPage{}, err
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return store.ExecutionPage{}, dbError(err)
	}
	defer rows.Close()
	page := store.ExecutionPage{Items: make([]store.Execution, 0, limit)}
	for rows.Next() {
		e, err := scanExecution(rows)
		if err != nil {
			return store.ExecutionPage{}, err
		}
		page.Items = append(page.Items, e)
	}
	if err := rows.Err(); err != nil {
		return store.ExecutionPage{}, dbError(err)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.Next, err = encodeCursor(q, page.Items[limit-1])
		if err != nil {
			return store.ExecutionPage{}, err
		}
	}
	return page, nil
}

var _ store.Store = (*Store)(nil)
