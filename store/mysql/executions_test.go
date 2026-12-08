package mysql

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit/store"
)

func TestExecutionCursor(t *testing.T) {
	q := store.ExecutionQuery{Namespace: "ns", JobName: "job", TriggerID: "trigger"}
	at := time.Date(2027, 1, 1, 12, 0, 0, 123456000, time.FixedZone("east", 3600))
	e := store.Execution{ID: string([]byte{255, 1}), StartedAt: at}
	cursor, err := encodeCursor(q, e)
	if err != nil {
		t.Fatal(err)
	}
	q.After = cursor
	c, err := decodeCursor(q)
	if err != nil || string(c.ID) != e.ID || !c.StartedAt.Equal(at) || c.StartedAt.Location() != time.UTC {
		t.Fatalf("cursor round trip: %+v %v", c, err)
	}
	q.Limit = 20
	if _, err := decodeCursor(q); err != nil {
		t.Fatal(err)
	}
	q.Namespace = "other"
	if _, err := decodeCursor(q); !errors.Is(err, store.ErrInvalid) {
		t.Fatal("accepted cursor for another namespace")
	}
}

func TestExecutionQuery(t *testing.T) {
	q := store.ExecutionQuery{Namespace: "ns", JobName: "job", TriggerID: "trigger"}
	query, args, limit, err := executionQuery(q)
	if err != nil || limit != 100 || len(args) != 4 || args[3] != 101 {
		t.Fatalf("query: %s %v %d %v", query, args, limit, err)
	}
	if !strings.Contains(query, "job_name = ? AND trigger_id = ?") || !strings.HasSuffix(query, "ORDER BY started_at DESC, id DESC LIMIT ?") {
		t.Fatal(query)
	}
	q.After, err = encodeCursor(q, store.Execution{ID: "id", StartedAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	query, args, _, err = executionQuery(q)
	if err != nil || len(args) != 7 || !strings.Contains(query, "started_at < ? OR (started_at = ? AND id < ?)") {
		t.Fatalf("next query: %s %v %v", query, args, err)
	}
}

func TestInvalidExecutionQuery(t *testing.T) {
	for _, q := range []store.ExecutionQuery{
		{},
		{Namespace: "ns", Limit: -1},
		{Namespace: "ns", Limit: 1001},
		{Namespace: "ns", After: "invalid!"},
		{Namespace: "ns", After: strings.Repeat("x", 4097)},
		{Namespace: "ns", JobName: strings.Repeat("x", 129)},
	} {
		if _, _, _, err := executionQuery(q); !errors.Is(err, store.ErrInvalid) {
			t.Fatalf("accepted invalid query: %+v", q)
		}
	}
}
