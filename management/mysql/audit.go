// Package mysql provides a namespace-scoped MySQL management audit provider.
package mysql

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/management"
	"github.com/alandtsang/cronkit/store"
)

type Audit struct {
	db        *sql.DB
	namespace string
}

var _ management.AuditSink = (*Audit)(nil)
var _ management.AuditReader = (*Audit)(nil)

// NewAudit uses a caller-owned pool and the existing cron_audit_logs migration.
func NewAudit(db *sql.DB, namespace string) (*Audit, error) {
	if db == nil || len(namespace) == 0 || len(namespace) > 128 {
		return nil, store.ErrInvalid
	}
	return &Audit{db: db, namespace: namespace}, nil
}
func (a *Audit) Record(ctx context.Context, e management.AuditEvent) error {
	if len(e.RequestID) == 0 || len(e.RequestID) > 128 || len(e.JobName) == 0 || len(e.JobName) > 128 || strings.TrimSpace(e.Actor) == "" || !utf8.ValidString(e.Actor) || utf8.RuneCountInString(e.Actor) > 256 {
		return store.ErrInvalid
	}
	switch e.Operation {
	case management.UpdateJob, management.PauseJob, management.ResumeJob, management.TriggerJob:
	default:
		return store.ErrInvalid
	}
	switch e.Outcome {
	case "attempted", "accepted", "outcome_unknown":
	default:
		return store.ErrInvalid
	}
	data, err := json.Marshal(struct {
		Outcome string `json:"outcome"`
	}{e.Outcome})
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, "INSERT INTO cron_audit_logs (namespace,job_name,actor,action,request_id,after_data,created_at) VALUES (?,?,?,?,?,?,UTC_TIMESTAMP(6))", a.namespace, e.JobName, e.Actor, string(e.Operation), e.RequestID, string(data))
	return err
}

type cursor struct {
	Namespace []byte `json:"namespace"`
	ID        uint64 `json:"id"`
}

func (a *Audit) ListAudit(ctx context.Context, q management.AuditQuery) (management.AuditPage, error) {
	out := management.AuditPage{Items: []management.AuditEntry{}}
	if q.Limit == 0 {
		q.Limit = 100
	}
	if q.Limit < 1 || q.Limit > 1000 || len(q.After) > 4096 {
		return out, store.ErrInvalid
	}
	query := "SELECT id,job_name,actor,action,request_id,after_data,created_at FROM cron_audit_logs WHERE namespace=?"
	args := []interface{}{a.namespace}
	if q.After != "" {
		raw, err := base64.RawURLEncoding.DecodeString(q.After)
		var c cursor
		if err != nil || json.Unmarshal(raw, &c) != nil || string(c.Namespace) != a.namespace || c.ID == 0 {
			return out, store.ErrInvalid
		}
		query += " AND id < ?"
		args = append(args, c.ID)
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, q.Limit+1)
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var last uint64
	for rows.Next() {
		var e management.AuditEntry
		var id uint64
		var job sql.NullString
		var data []byte
		if err := rows.Scan(&id, &job, &e.Actor, &e.Operation, &e.RequestID, &data, &e.At); err != nil {
			return out, err
		}
		if len(out.Items) == q.Limit {
			raw, err := json.Marshal(cursor{Namespace: []byte(a.namespace), ID: last})
			if err != nil {
				return out, err
			}
			out.Next = base64.RawURLEncoding.EncodeToString(raw)
			break
		}
		var payload struct {
			Outcome string `json:"outcome"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return out, err
		}
		e.ID = strconv.FormatUint(id, 10)
		e.JobName = job.String
		e.Outcome = payload.Outcome
		e.At = e.At.UTC()
		out.Items = append(out.Items, e)
		last = id
	}
	return out, rows.Err()
}
