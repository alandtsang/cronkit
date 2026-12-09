package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alandtsang/cronkit"
	ml "github.com/alandtsang/cronkit/locker/mysql"
	"github.com/alandtsang/cronkit/management"
	ma "github.com/alandtsang/cronkit/management/mysql"
)

func TestManagementAcceptance(t *testing.T) {
	db, s := database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ns := unique(t)
	createJob(t, ctx, s, ns)
	createJob(t, ctx, s, unique(t))
	l, err := ml.New(db)
	if err != nil {
		t.Fatal(err)
	}
	m, err := cronkit.NewDurable(cronkit.DurableOptions{Store: s, Locker: l, Namespace: ns, InstanceID: unique(t)})
	if err != nil {
		t.Fatal(err)
	}
	audit, err := ma.NewAudit(db, ns)
	if err != nil {
		t.Fatal(err)
	}
	h, err := management.NewWebHandler(m, management.Options{
		Authenticate: func(r *http.Request) (management.Principal, error) {
			return management.Principal{ID: "acceptance", Role: management.Role(r.Header.Get("X-Test-Role"))}, nil
		},
		Audit: audit, AuditReader: audit,
		VerifyMutation: func(r *http.Request, _ management.Principal) bool { return r.Header.Get("X-Test-Verified") == "yes" },
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/tools/cron/", http.StripPrefix("/tools/cron", h))
	call := func(method, path, role, body, key string, verified bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/tools/cron/api/v1/"+path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("X-Test-Role", role)
		req.Header.Set("Content-Type", "application/json")
		if verified {
			req.Header.Set("X-Test-Verified", "yes")
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	call("POST", "jobs/job/trigger", "viewer", "", "request", true, 403)
	call("POST", "jobs/job/trigger", "operator", "", "request", false, 403)
	a := call("POST", "jobs/job/trigger", "operator", "", "request", true, 202)
	b := call("POST", "jobs/job/trigger", "operator", "", "request", true, 202)
	var first, second struct {
		ID string `json:"trigger_id"`
	}
	if json.Unmarshal(a.Body.Bytes(), &first) != nil || json.Unmarshal(b.Body.Bytes(), &second) != nil || first.ID == "" || first.ID != second.ID {
		t.Fatal("idempotency mismatch")
	}
	call("GET", "audit-logs", "viewer", "", "", false, 403)
	w := call("GET", "audit-logs", "admin", "", "", false, 200)
	var page struct {
		Items []management.AuditEntry `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Items) != 4 {
		t.Fatal(w.Body.String(), err)
	}
	call("GET", "executions?namespace=other", "admin", "", "", false, 400)
	call("GET", "dashboard", "viewer", "", "", false, 200)
	call("GET", "metrics", "viewer", "", "", false, 200)
}
