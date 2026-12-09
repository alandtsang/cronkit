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

type fakeBackend struct {
	calls int
	err   error
	name  string
}

func (b *fakeBackend) ListJobs(context.Context) ([]store.JobConfig, error) {
	b.calls++
	return nil, b.err
}

func (b *fakeBackend) GetJob(_ context.Context, name string) (store.JobConfig, error) {
	b.calls++
	b.name = name
	return store.JobConfig{Key: store.JobKey{Name: name}, Version: 9007199254740993}, b.err
}

func auth(role Role) Authenticate {
	return func(*http.Request) (Principal, error) {
		return Principal{ID: "test", Role: role}, nil
	}
}

func TestReadJobs(t *testing.T) {
	for _, tc := range []struct {
		name, method, path string
		opts               Options
		err                error
		status, calls      int
		body               string
	}{
		{"default deny", "GET", "/api/v1/jobs", Options{}, nil, 401, 0, "unauthenticated"},
		{"unknown role", "GET", "/api/v1/jobs", Options{Authenticate: auth("unknown")}, nil, 403, 0, "forbidden"},
		{"custom deny", "GET", "/api/v1/jobs", Options{Authenticate: auth(Admin), Authorize: func(*http.Request, Principal, Operation) bool { return false }}, nil, 403, 0, "forbidden"},
		{"viewer list", "GET", "/api/v1/jobs", Options{Authenticate: auth(Viewer)}, nil, 200, 1, `"items":[]`},
		{"operator detail", "GET", "/api/v1/jobs/a%20b", Options{Authenticate: auth(Operator)}, nil, 200, 1, `"version":"9007199254740993"`},
		{"admin read", "GET", "/api/v1/jobs/job", Options{Authenticate: auth(Admin)}, nil, 200, 1, `"name":"job"`},
		{"no writes", "PATCH", "/api/v1/jobs/job", Options{Authenticate: auth(Admin)}, nil, 405, 0, "method_not_allowed"},
		{"encoded slash", "GET", "/api/v1/jobs/a%2Fb", Options{Authenticate: auth(Viewer)}, nil, 400, 0, "invalid"},
		{"unknown route", "GET", "/api/v1/jobs/job/trigger", Options{Authenticate: auth(Admin)}, nil, 404, 0, "not_found"},
		{"missing", "GET", "/api/v1/jobs/job", Options{Authenticate: auth(Viewer)}, store.ErrNotFound, 404, 1, "not_found"},
		{"unavailable", "GET", "/api/v1/jobs", Options{Authenticate: auth(Viewer)}, store.ErrUnavailable, 503, 1, "unavailable"},
		{"sanitize", "GET", "/api/v1/jobs", Options{Authenticate: auth(Viewer)}, errors.New("secret DSN"), 500, 1, "internal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &fakeBackend{err: tc.err}
			h, err := NewHandler(b, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || b.calls != tc.calls || !strings.Contains(w.Body.String(), tc.body) || strings.Contains(w.Body.String(), "secret DSN") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, b.calls, w.Body.String())
			}
			if tc.name == "operator detail" && b.name != "a b" {
				t.Fatal(b.name)
			}
		})
	}
}

func TestMount(t *testing.T) {
	h, err := NewHandler(&fakeBackend{}, Options{Authenticate: auth(Viewer)})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/cron/", http.StripPrefix("/cron", h))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/cron/api/v1/jobs", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestNilBackend(t *testing.T) {
	if _, err := NewHandler(nil, Options{}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := DurableBackend(nil); err == nil {
		t.Fatal("expected error")
	}
}
