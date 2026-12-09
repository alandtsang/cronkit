package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/store"
)

type historyFake struct {
	fakeBackend
	query        store.ExecutionQuery
	historyCalls int
}

func (b *historyFake) ListExecutions(_ context.Context, q store.ExecutionQuery) (store.ExecutionPage, error) {
	b.query = q
	b.historyCalls++
	return store.ExecutionPage{Next: "cursor"}, nil
}
func (b *historyFake) GetExecution(_ context.Context, id string) (store.Execution, error) {
	b.historyCalls++
	return store.Execution{ID: id, Error: "secret", ConfigVersion: 9007199254740993}, nil
}
func (b *historyFake) ListInstances(context.Context) ([]cronkit.InstanceInfo, error) {
	b.historyCalls++
	return []cronkit.InstanceInfo{{Instance: store.Instance{ID: "worker"}, Offline: true}}, nil
}

func TestHistoryRoutes(t *testing.T) {
	for _, tc := range []struct {
		path, method  string
		status, calls int
		body          string
	}{
		{"/api/v1/executions?limit=5&after=abc&job_name=job", "GET", 200, 1, `"next":"cursor"`},
		{"/api/v1/jobs/job/executions", "GET", 200, 1, `"items":[]`},
		{"/api/v1/executions/id", "GET", 200, 1, `"config_version":"9007199254740993"`},
		{"/api/v1/instances", "GET", 200, 1, `"offline":true`},
		{"/api/v1/executions?namespace=other", "GET", 400, 0, "invalid"},
		{"/api/v1/executions?limit=1001", "GET", 400, 0, "invalid"},
		{"/api/v1/executions?limit=1&limit=2", "GET", 400, 0, "invalid"},
		{"/api/v1/jobs/job/executions?job_name=other", "GET", 400, 0, "invalid"},
		{"/api/v1/executions/a%2Fb", "GET", 400, 0, "invalid"},
		{"/api/v1/executions/id", "POST", 405, 0, "method_not_allowed"},
	} {
		t.Run(tc.path+tc.method, func(t *testing.T) {
			b := &historyFake{}
			h, err := NewHandler(b, Options{Authenticate: auth(Viewer)})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || b.historyCalls != tc.calls || !strings.Contains(w.Body.String(), tc.body) || strings.Contains(w.Body.String(), "secret") {
				t.Fatal(w.Code, b.historyCalls, w.Body.String())
			}
			if strings.Contains(tc.path, "limit=5") && (b.query.Limit != 5 || b.query.After != "abc" || b.query.JobName != "job" || b.query.Namespace != "") {
				t.Fatal(b.query)
			}
		})
	}
}

func TestHistoryAuthorization(t *testing.T) {
	b := &historyFake{}
	h, err := NewHandler(b, Options{Authenticate: auth(Viewer), Authorize: func(_ *http.Request, _ Principal, op Operation) bool { return op == ReadJobs }})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/executions", nil))
	if w.Code != 403 || b.historyCalls != 0 {
		t.Fatal(w.Code, b.historyCalls)
	}
}
