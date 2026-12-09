package management

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/alandtsang/cronkit"
)

type previewRequest struct {
	Schedule string     `json:"schedule"`
	Timezone string     `json:"timezone"`
	From     *time.Time `json:"from"`
	Count    *int       `json:"count"`
}

func (h *handler) servePreview(w http.ResponseWriter, r *http.Request, p Principal, path string) bool {
	if path != "/api/v1/schedules/preview" {
		return false
	}
	if !permits(p, PreviewSchedule) || (h.opts.Authorize != nil && !h.opts.Authorize(r, p, PreviewSchedule)) {
		fail(w, 403, "forbidden", "access denied")
		return true
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, 405, "method_not_allowed", "method not allowed")
		return true
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		fail(w, 400, "invalid", "invalid content type")
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var q previewRequest
	if err := d.Decode(&q); err != nil {
		fail(w, 400, "invalid", "invalid preview request")
		return true
	}
	if err := d.Decode(new(interface{})); err != io.EOF {
		fail(w, 400, "invalid", "invalid preview request")
		return true
	}
	from := time.Now().UTC()
	count := 10
	if q.From != nil {
		from = q.From.UTC()
	}
	if q.Count != nil {
		count = *q.Count
	}
	// Bound the calendar range so the response remains RFC3339 representable.
	if from.Year() < 1970 || from.Year() > 9900 {
		fail(w, 400, "invalid", "invalid start time")
		return true
	}
	items, err := cronkit.PreviewSchedule(q.Schedule, q.Timezone, from, count)
	if err != nil {
		backendError(w, err)
		return true
	}
	writeJSON(w, 200, struct {
		From     time.Time   `json:"from"`
		Items    []time.Time `json:"items"`
		Complete bool        `json:"complete"`
	}{from, items, len(items) == count})
	return true
}
