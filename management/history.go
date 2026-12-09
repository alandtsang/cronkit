package management

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alandtsang/cronkit/store"
)

type executionDTO struct {
	ID            string               `json:"id"`
	TriggerID     string               `json:"trigger_id"`
	JobName       string               `json:"job_name"`
	Attempt       int                  `json:"attempt"`
	ConfigVersion string               `json:"config_version"`
	InstanceID    string               `json:"instance_id"`
	State         store.ExecutionState `json:"state"`
	StartedAt     time.Time            `json:"started_at"`
	FinishedAt    *time.Time           `json:"finished_at"`
	Error         string               `json:"error"`
}

func toExecution(e store.Execution) executionDTO {
	var finished *time.Time
	if !e.FinishedAt.IsZero() {
		t := e.FinishedAt.UTC()
		finished = &t
	}
	// Handler error strings can contain secrets. Expose only a generic marker.
	message := ""
	if e.Error != "" {
		message = "execution error recorded"
	}
	return executionDTO{ID: e.ID, TriggerID: e.TriggerID, JobName: e.Job.Name, Attempt: e.Attempt, ConfigVersion: strconv.FormatUint(e.ConfigVersion, 10), InstanceID: e.InstanceID, State: e.State, StartedAt: e.StartedAt.UTC(), FinishedAt: finished, Error: message}
}

type instanceDTO struct {
	ID          string              `json:"id"`
	Hostname    string              `json:"hostname"`
	State       store.InstanceState `json:"state"`
	Jobs        []string            `json:"jobs"`
	HeartbeatAt time.Time           `json:"heartbeat_at"`
	Offline     bool                `json:"offline"`
}

func validSegment(s string) bool {
	return len(s) > 0 && len(s) <= 128 && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00/") && s != "." && s != ".."
}

func (h *handler) serveHistory(w http.ResponseWriter, r *http.Request, p Principal, path string) bool {
	const executions = "/api/v1/executions"
	const instances = "/api/v1/instances"
	const jobs = "/api/v1/jobs/"
	op := ReadExecutions
	var jobRaw, idRaw string
	detail := false
	switch {
	case path == instances:
		op = ReadInstances
	case path == executions:
	case strings.HasPrefix(path, executions+"/"):
		detail = true
		idRaw = strings.TrimPrefix(path, executions+"/")
	case strings.HasPrefix(path, jobs) && strings.HasSuffix(path, "/executions"):
		jobRaw = strings.TrimSuffix(strings.TrimPrefix(path, jobs), "/executions")
		if jobRaw == "" || strings.Contains(jobRaw, "/") {
			return false
		}
	default:
		return false
	}
	if !permits(p, op) || (h.opts.Authorize != nil && !h.opts.Authorize(r, p, op)) {
		fail(w, 403, "forbidden", "access denied")
		return true
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(w, 405, "method_not_allowed", "method not allowed")
		return true
	}
	if op == ReadInstances {
		b, ok := h.backend.(InstanceBackend)
		if !ok {
			fail(w, 501, "unsupported", "instance query unavailable")
			return true
		}
		rows, err := b.ListInstances(r.Context())
		if err != nil {
			backendError(w, err)
			return true
		}
		out := make([]instanceDTO, 0, len(rows))
		for _, i := range rows {
			names := append([]string{}, i.Jobs...)
			out = append(out, instanceDTO{ID: i.ID, Hostname: i.Hostname, State: i.State, Jobs: names, HeartbeatAt: i.HeartbeatAt.UTC(), Offline: i.Offline})
		}
		writeJSON(w, 200, struct {
			Items []instanceDTO `json:"items"`
		}{out})
		return true
	}
	b, ok := h.backend.(HistoryBackend)
	if !ok {
		fail(w, 501, "unsupported", "execution query unavailable")
		return true
	}
	if detail {
		id, err := url.PathUnescape(idRaw)
		if err != nil || !validSegment(id) {
			fail(w, 400, "invalid", "invalid execution ID")
			return true
		}
		e, err := b.GetExecution(r.Context(), id)
		if err != nil {
			backendError(w, err)
			return true
		}
		writeJSON(w, 200, toExecution(e))
		return true
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, 400, "invalid", "invalid query")
		return true
	}
	for k, v := range values {
		if len(v) != 1 || (k != "limit" && k != "after" && k != "job_name" && k != "trigger_id") {
			fail(w, 400, "invalid", "invalid query")
			return true
		}
	}
	q := store.ExecutionQuery{Limit: 100, After: values.Get("after"), JobName: values.Get("job_name"), TriggerID: values.Get("trigger_id")}
	if values.Has("limit") {
		q.Limit, err = strconv.Atoi(values.Get("limit"))
		if err != nil || q.Limit < 1 || q.Limit > 1000 {
			fail(w, 400, "invalid", "invalid limit")
			return true
		}
	}
	if jobRaw != "" {
		job, err := url.PathUnescape(jobRaw)
		if err != nil || !validSegment(job) || (values.Has("job_name") && q.JobName != job) {
			fail(w, 400, "invalid", "invalid job filter")
			return true
		}
		q.JobName = job
	}
	if len(q.After) > 8192 || (q.JobName != "" && !validSegment(q.JobName)) || (q.TriggerID != "" && !validSegment(q.TriggerID)) {
		fail(w, 400, "invalid", "invalid query")
		return true
	}
	page, err := b.ListExecutions(r.Context(), q)
	if err != nil {
		backendError(w, err)
		return true
	}
	out := make([]executionDTO, 0, len(page.Items))
	for _, e := range page.Items {
		out = append(out, toExecution(e))
	}
	writeJSON(w, 200, struct {
		Items []executionDTO `json:"items"`
		Next  string         `json:"next"`
	}{out, page.Next})
	return true
}
