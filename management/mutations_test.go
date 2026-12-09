package management

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alandtsang/cronkit/store"
)

type mutationFake struct {
	fakeBackend
	writes int
	key    string
}

func (b *mutationFake) UpdateJob(_ context.Context, j store.JobConfig, v uint64) (store.JobConfig, error) {
	b.writes++
	j.Version = v + 1
	return j, nil
}
func (b *mutationFake) Trigger(_ context.Context, _ string, key string) (store.Trigger, error) {
	b.writes++
	b.key = key
	return store.Trigger{ID: "trigger", State: store.Pending}, nil
}

type auditFake struct {
	events []AuditEvent
	failAt int
}

func (a *auditFake) Record(_ context.Context, e AuditEvent) error {
	a.events = append(a.events, e)
	if len(a.events) == a.failAt {
		return errors.New("audit failure")
	}
	return nil
}

func TestMutations(t *testing.T) {
	for _, tc := range []struct {
		method, path, body, key        string
		role                           Role
		verify                         bool
		failAt, status, writes, events int
	}{
		{"POST", "/api/v1/jobs/job/trigger", "", "req", Viewer, true, 0, 403, 0, 0},
		{"POST", "/api/v1/jobs/job/trigger", "", "req", Operator, false, 0, 403, 0, 0},
		{"POST", "/api/v1/jobs/job/trigger", "", "", Operator, true, 0, 400, 0, 0},
		{"POST", "/api/v1/jobs/job/trigger", "", "req", Operator, true, 1, 503, 0, 1},
		{"POST", "/api/v1/jobs/job/trigger", "", "req", Operator, true, 2, 503, 1, 2},
		{"POST", "/api/v1/jobs/job/trigger", "", "req", Operator, true, 0, 202, 1, 2},
		{"POST", "/api/v1/jobs/job/pause", "", "", Operator, true, 0, 200, 1, 2},
		{"POST", "/api/v1/jobs/job/resume", "", "", Operator, true, 0, 200, 1, 2},
		{"PATCH", "/api/v1/jobs/job", `{"expected_version":"9007199254740993","enabled":true}`, "", Operator, true, 0, 403, 0, 0},
		{"PATCH", "/api/v1/jobs/job", `{"expected_version":"1","enabled":true}`, "", Admin, true, 0, 409, 0, 2},
		{"PATCH", "/api/v1/jobs/job", `{"expected_version":"9007199254740993","enabled":true}`, "", Admin, true, 0, 200, 1, 2},
		{"PATCH", "/api/v1/jobs/job", `{"expected_version":"1","namespace":"other"}`, "", Admin, true, 0, 400, 0, 0},
	} {
		b := &mutationFake{}
		a := &auditFake{failAt: tc.failAt}
		h, err := NewHandler(b, Options{Authenticate: auth(tc.role), Audit: a, VerifyMutation: func(*http.Request, Principal) bool { return tc.verify }})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		if tc.key != "" {
			r.Header.Set("Idempotency-Key", tc.key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || b.writes != tc.writes || len(a.events) != tc.events {
			t.Fatalf("%s %s: status=%d writes=%d events=%d body=%s", tc.method, tc.path, w.Code, b.writes, len(a.events), w.Body.String())
		}
		if tc.events == 2 && (a.events[0].RequestID != a.events[1].RequestID || a.events[0].Actor != "test") {
			t.Fatal(a.events)
		}
		if tc.status == 202 && b.key != tc.key {
			t.Fatal(b.key)
		}
	}
}
