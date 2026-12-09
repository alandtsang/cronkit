package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type auditReaderFake struct{ calls int }

func (a *auditReaderFake) ListAudit(context.Context, AuditQuery) (AuditPage, error) {
	a.calls++
	return AuditPage{}, nil
}
func TestAuditQuery(t *testing.T) {
	for _, tc := range []struct {
		role          Role
		path          string
		status, calls int
	}{
		{Admin, "/api/v1/audit-logs", 200, 1},
		{Viewer, "/api/v1/audit-logs", 403, 0},
		{Operator, "/api/v1/audit-logs", 403, 0},
		{Admin, "/api/v1/audit-logs?namespace=other", 400, 0},
		{Admin, "/api/v1/audit-logs?limit=1001", 400, 0},
	} {
		a := &auditReaderFake{}
		h, err := NewHandler(&fakeBackend{}, Options{Authenticate: auth(tc.role), AuditReader: a})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.status || a.calls != tc.calls {
			t.Fatal(w.Code, a.calls, w.Body.String())
		}
	}
}
