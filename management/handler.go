package management

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/store"
)

type Options struct {
	Authenticate   Authenticate
	Authorize      Authorize
	Audit          AuditSink
	AuditReader    AuditReader
	VerifyMutation func(*http.Request, Principal) bool
}

type handler struct {
	backend Backend
	opts    Options
}

// NewHandler returns a management handler. Missing authentication
// denies every request. Mount with http.StripPrefix if using a base path.
func NewHandler(backend Backend, opts Options) (http.Handler, error) {
	if backend == nil {
		return nil, errors.New("management: nil backend")
	}
	return &handler{backend: backend, opts: opts}, nil
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		data = []byte(`{"error":{"code":"internal","message":"internal error"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Error apiError `json:"error"`
	}{apiError{code, message}})
}

func backendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, 404, "not_found", "resource not found")
	case errors.Is(err, store.ErrInvalid):
		fail(w, 400, "invalid", "invalid request")
	case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrJobDisabled), errors.Is(err, store.ErrStaleConfig):
		fail(w, 409, "conflict", "job state or version conflict")
	case errors.Is(err, store.ErrUnavailable):
		fail(w, 503, "unavailable", "backend unavailable")
	default:
		fail(w, 500, "internal", "internal error")
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if h.opts.Authenticate == nil {
		fail(w, 401, "unauthenticated", "authentication required")
		return
	}
	p, err := h.opts.Authenticate(r)
	if err != nil || strings.TrimSpace(p.ID) == "" {
		fail(w, 401, "unauthenticated", "authentication required")
		return
	}
	const base = "/api/v1/jobs"
	path := r.URL.EscapedPath()
	if h.serveDashboard(w, r, p, path) || h.serveAudit(w, r, p, path) || h.servePreview(w, r, p, path) || h.serveMutation(w, r, p, path) || h.serveHistory(w, r, p, path) {
		return
	}
	if path != base && !strings.HasPrefix(path, base+"/") {
		fail(w, 404, "not_found", "route not found")
		return
	}
	if !permits(p, ReadJobs) || (h.opts.Authorize != nil && !h.opts.Authorize(r, p, ReadJobs)) {
		fail(w, 403, "forbidden", "access denied")
		return
	}
	var name string
	if path != base {
		raw := strings.TrimPrefix(path, base+"/")
		if strings.Contains(raw, "/") {
			fail(w, 404, "not_found", "route not found")
			return
		}
		name, err = url.PathUnescape(raw)
		if err != nil || len(name) == 0 || len(name) > 128 || !utf8.ValidString(name) || strings.ContainsAny(name, "\x00/") || name == "." || name == ".." {
			fail(w, 400, "invalid", "invalid job name")
			return
		}
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(w, 405, "method_not_allowed", "method not allowed")
		return
	}
	if path == base {
		jobs, err := h.backend.ListJobs(r.Context())
		if err != nil {
			backendError(w, err)
			return
		}
		out := make([]jobDTO, 0, len(jobs))
		for _, j := range jobs {
			out = append(out, toJob(j))
		}
		writeJSON(w, 200, struct {
			Items []jobDTO `json:"items"`
		}{out})
		return
	}
	j, err := h.backend.GetJob(r.Context(), name)
	if err != nil {
		backendError(w, err)
		return
	}
	writeJSON(w, 200, toJob(j))
}
