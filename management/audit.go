package management

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type AuditEntry struct {
	ID        string    `json:"id"`
	RequestID string    `json:"request_id"`
	Actor     string    `json:"actor"`
	Operation Operation `json:"operation"`
	JobName   string    `json:"job_name"`
	Outcome   string    `json:"outcome"`
	At        time.Time `json:"at"`
}

type AuditQuery struct {
	Limit int
	After string
}
type AuditPage struct {
	Items []AuditEntry `json:"items"`
	Next  string       `json:"next"`
}

// AuditReader must enforce the same namespace scope as the management handler.
type AuditReader interface {
	ListAudit(context.Context, AuditQuery) (AuditPage, error)
}

func (h *handler) serveAudit(w http.ResponseWriter, r *http.Request, p Principal, path string) bool {
	if path != "/api/v1/audit-logs" {
		return false
	}
	if !permits(p, ReadAudit) || (h.opts.Authorize != nil && !h.opts.Authorize(r, p, ReadAudit)) {
		fail(w, 403, "forbidden", "access denied")
		return true
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(w, 405, "method_not_allowed", "method not allowed")
		return true
	}
	reader := h.opts.AuditReader
	if reader == nil {
		fail(w, 501, "unsupported", "audit query unavailable")
		return true
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, 400, "invalid", "invalid query")
		return true
	}
	for k, a := range v {
		if len(a) != 1 || (k != "limit" && k != "after") {
			fail(w, 400, "invalid", "invalid query")
			return true
		}
	}
	q := AuditQuery{Limit: 100, After: v.Get("after")}
	if v.Has("limit") {
		q.Limit, err = strconv.Atoi(v.Get("limit"))
	}
	if err != nil || q.Limit < 1 || q.Limit > 1000 || len(q.After) > 4096 {
		fail(w, 400, "invalid", "invalid query")
		return true
	}
	page, err := reader.ListAudit(r.Context(), q)
	if err != nil {
		backendError(w, err)
		return true
	}
	if page.Items == nil {
		page.Items = []AuditEntry{}
	}
	writeJSON(w, 200, page)
	return true
}
