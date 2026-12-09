package management

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSchedulePreview(t *testing.T) {
	for _, tc := range []struct {
		method, body string
		role         Role
		status       int
		want         string
	}{
		{"POST", `{"schedule":"*/5 * * * *","from":"2026-12-09T00:00:00Z","count":2}`, Viewer, 200, "2026-12-09T00:05:00Z"},
		{"POST", `{"schedule":"0 0 31 2 *"}`, Admin, 200, `"complete":false`},
		{"POST", `{"schedule":"@every 1m"}`, Viewer, 400, "invalid"},
		{"POST", `{"schedule":"* * * * *","count":101}`, Viewer, 400, "invalid"},
		{"POST", `{"schedule":"* * * * *","namespace":"other"}`, Viewer, 400, "invalid"},
		{"POST", `{"schedule":"* * * * *"} {}`, Viewer, 400, "invalid"},
		{"POST", `{"schedule":"* * * * *"}`, Role("unknown"), 403, "forbidden"},
		{"GET", "", Viewer, 405, "method_not_allowed"},
	} {
		h, err := NewHandler(&fakeBackend{}, Options{Authenticate: auth(tc.role)})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(tc.method, "/api/v1/schedules/preview", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
func TestPreviewCustomDeny(t *testing.T) {
	h, err := NewHandler(&fakeBackend{}, Options{Authenticate: auth(Viewer), Authorize: func(*http.Request, Principal, Operation) bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/schedules/preview", nil))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
