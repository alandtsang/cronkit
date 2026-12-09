package management

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/store"
)

type MutationBackend interface {
	UpdateJob(context.Context, store.JobConfig, uint64) (store.JobConfig, error)
	Trigger(context.Context, string, string) (store.Trigger, error)
}

var _ MutationBackend = (*cronkit.DurableManager)(nil)

// AuditEvent records an attempt and its separately recorded outcome.
// A backend error may mean the mutation committed; never infer rollback.
type AuditEvent struct {
	RequestID string
	Actor     string
	Operation Operation
	JobName   string
	Outcome   string
	At        time.Time
}

// AuditSink must be concurrency safe and persist events in the host's namespace.
type AuditSink interface {
	Record(context.Context, AuditEvent) error
}

type patchRequest struct {
	ExpectedVersion string  `json:"expected_version"`
	Schedule        *string `json:"schedule"`
	Timezone        *string `json:"timezone"`
	Enabled         *bool   `json:"enabled"`
}

func decodePatch(w http.ResponseWriter, r *http.Request, v *patchRequest) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return store.ErrInvalid
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(interface{})); err != io.EOF {
		return store.ErrInvalid
	}
	return nil
}

func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	if r.Body == nil {
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	data, err := io.ReadAll(r.Body)
	return err == nil && len(strings.TrimSpace(string(data))) == 0
}

func (h *handler) serveMutation(w http.ResponseWriter, r *http.Request, p Principal, path string) bool {
	const prefix = "/api/v1/jobs/"
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, prefix), "/")
	var op Operation
	if len(parts) == 1 && r.Method == http.MethodPatch {
		op = UpdateJob
	} else if len(parts) == 2 && r.Method == http.MethodPost {
		switch parts[1] {
		case "pause":
			op = PauseJob
		case "resume":
			op = ResumeJob
		case "trigger":
			op = TriggerJob
		default:
			return false
		}
	} else {
		return false
	}
	// Preserve read-only behavior when mutation support has not been enabled.
	if h.opts.Audit == nil && h.opts.VerifyMutation == nil {
		return false
	}
	if !permits(p, op) || (h.opts.Authorize != nil && !h.opts.Authorize(r, p, op)) {
		fail(w, 403, "forbidden", "access denied")
		return true
	}
	if h.opts.VerifyMutation == nil || !h.opts.VerifyMutation(r, p) {
		fail(w, 403, "forbidden", "mutation verification required")
		return true
	}
	b, ok := h.backend.(MutationBackend)
	if !ok || h.opts.Audit == nil {
		fail(w, 503, "unavailable", "mutation unavailable")
		return true
	}
	name, err := unescapeMutationName(parts[0])
	if err != nil {
		fail(w, 400, "invalid", "invalid job name")
		return true
	}
	var patch patchRequest
	var expected uint64
	var key string
	if op == UpdateJob {
		if err := decodePatch(w, r, &patch); err != nil {
			fail(w, 400, "invalid", "invalid patch")
			return true
		}
		expected, err = strconv.ParseUint(patch.ExpectedVersion, 10, 64)
		if err != nil || expected == 0 || (patch.Schedule == nil && patch.Timezone == nil && patch.Enabled == nil) {
			fail(w, 400, "invalid", "expected version and changes required")
			return true
		}
	} else {
		if !emptyBody(w, r) {
			fail(w, 400, "invalid", "body must be empty")
			return true
		}
		if op == TriggerJob {
			keys := r.Header.Values("Idempotency-Key")
			if len(keys) != 1 || !validRequestKey(keys[0]) {
				fail(w, 400, "invalid", "valid idempotency key required")
				return true
			}
			key = keys[0]
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		fail(w, 500, "internal", "internal error")
		return true
	}
	event := AuditEvent{RequestID: hex.EncodeToString(random[:]), Actor: p.ID, Operation: op, JobName: name, Outcome: "attempted", At: time.Now().UTC()}
	if err := h.opts.Audit.Record(r.Context(), event); err != nil {
		fail(w, 503, "unavailable", "audit unavailable")
		return true
	}
	var response interface{}
	status := 200
	if op == TriggerJob {
		var tr store.Trigger
		tr, err = b.Trigger(r.Context(), name, key)
		response = struct {
			TriggerID string             `json:"trigger_id"`
			State     store.TriggerState `json:"state"`
		}{tr.ID, tr.State}
		status = 202
	} else {
		var j store.JobConfig
		j, err = h.backend.GetJob(r.Context(), name)
		if err == nil {
			version := j.Version
			if op == UpdateJob {
				if expected != version {
					err = store.ErrConflict
				} else {
					if patch.Schedule != nil {
						j.Schedule = *patch.Schedule
					}
					if patch.Timezone != nil {
						j.Timezone = *patch.Timezone
					}
					if patch.Enabled != nil {
						j.Enabled = *patch.Enabled
					}
				}
			} else {
				j.Enabled = op == ResumeJob
			}
			if err == nil {
				j, err = b.UpdateJob(r.Context(), j, version)
			}
		}
		response = toJob(j)
	}
	event.At = time.Now().UTC()
	event.Outcome = "accepted"
	if err != nil {
		event.Outcome = "outcome_unknown"
	}
	auditCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	auditErr := h.opts.Audit.Record(auditCtx, event)
	cancel()
	if auditErr != nil {
		fail(w, 503, "audit_outcome_unknown", "mutation may have committed; reconcile before retry")
		return true
	}
	if err != nil {
		backendError(w, err)
		return true
	}
	writeJSON(w, status, response)
	return true
}

func validRequestKey(s string) bool {
	if len(s) < 1 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == ':') {
			return false
		}
	}
	return true
}

func unescapeMutationName(raw string) (string, error) {
	name, err := url.PathUnescape(raw)
	if err != nil || !validSegment(name) {
		return "", errors.New("invalid job name")
	}
	return name, nil
}
