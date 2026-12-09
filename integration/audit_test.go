package integration

import (
	"context"
	"errors"
	"github.com/alandtsang/cronkit/management"
	auditmysql "github.com/alandtsang/cronkit/management/mysql"
	"github.com/alandtsang/cronkit/store"
	"testing"
	"time"
)

func TestMySQLAudit(t *testing.T) {
	db, _ := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a, err := auditmysql.NewAudit(db, unique(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := auditmysql.NewAudit(db, unique(t))
	if err != nil {
		t.Fatal(err)
	}
	e := management.AuditEvent{RequestID: unique(t), Actor: "admin", JobName: "job", Operation: management.TriggerJob, Outcome: "attempted"}
	if err := a.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	e.Outcome = "accepted"
	if err := a.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	p, err := a.ListAudit(ctx, management.AuditQuery{Limit: 1})
	if err != nil || len(p.Items) != 1 || p.Items[0].Outcome != "accepted" || p.Next == "" {
		t.Fatal(p, err)
	}
	p2, err := a.ListAudit(ctx, management.AuditQuery{Limit: 1, After: p.Next})
	if err != nil || len(p2.Items) != 1 || p2.Items[0].Outcome != "attempted" || p2.Next != "" {
		t.Fatal(p2, err)
	}
	if _, err := b.ListAudit(ctx, management.AuditQuery{After: p.Next}); !errors.Is(err, store.ErrInvalid) {
		t.Fatal(err)
	}
	empty, err := b.ListAudit(ctx, management.AuditQuery{})
	if err != nil || len(empty.Items) != 0 {
		t.Fatal(empty, err)
	}
}
