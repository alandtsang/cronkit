package management

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/alandtsang/cronkit/store"
)

type Dashboard struct {
	AsOf        time.Time                    `json:"as_of"`
	Since       time.Time                    `json:"since"`
	Jobs        int                          `json:"jobs"`
	Enabled     int                          `json:"enabled"`
	Instances   int                          `json:"instances"`
	Online      int                          `json:"online"`
	Offline     int                          `json:"offline"`
	Draining    int                          `json:"draining"`
	Attempts    map[store.ExecutionState]int `json:"attempts"`
	Trend       []DailyAttempts              `json:"trend"`
	SuccessRate *float64                     `json:"success_rate"`
	Truncated   bool                         `json:"truncated"`
}
type DailyAttempts struct {
	Date     string `json:"date"`
	Attempts int    `json:"attempts"`
	Success  int    `json:"success"`
}

// CollectDashboard samples at most 1000 persisted attempts over seven UTC
// calendar days, including today. Counts are not a transactional snapshot.
func CollectDashboard(ctx context.Context, b Backend, now time.Time) (Dashboard, error) {
	now = now.UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	d := Dashboard{AsOf: now, Since: midnight.AddDate(0, 0, -6), Attempts: map[store.ExecutionState]int{}, Trend: make([]DailyAttempts, 7)}
	for i := range d.Trend {
		d.Trend[i].Date = d.Since.AddDate(0, 0, i).Format("2006-01-02")
	}
	history, ok := b.(HistoryBackend)
	if !ok {
		return d, store.ErrUnavailable
	}
	instances, ok := b.(InstanceBackend)
	if !ok {
		return d, store.ErrUnavailable
	}
	jobs, err := b.ListJobs(ctx)
	if err != nil {
		return d, err
	}
	d.Jobs = len(jobs)
	for _, j := range jobs {
		if j.Enabled {
			d.Enabled++
		}
	}
	nodes, err := instances.ListInstances(ctx)
	if err != nil {
		return d, err
	}
	d.Instances = len(nodes)
	for _, n := range nodes {
		if n.Offline {
			d.Offline++
		} else if n.State == store.Draining {
			d.Draining++
		} else {
			d.Online++
		}
	}
	page, err := history.ListExecutions(ctx, store.ExecutionQuery{Limit: 1000})
	if err != nil {
		return d, err
	}
	d.Truncated = page.Next != ""
	for _, e := range page.Items {
		at := e.StartedAt.UTC()
		if at.Before(d.Since) {
			d.Truncated = false
			break
		}
		if at.After(now) {
			continue
		}
		d.Attempts[e.State]++
		i := int(at.Sub(d.Since) / (24 * time.Hour))
		d.Trend[i].Attempts++
		if e.State == store.Succeeded {
			d.Trend[i].Success++
		}
	}
	total := 0
	for _, s := range []store.ExecutionState{store.Succeeded, store.Failed, store.TimedOut, store.ExecutionLost, store.ExecutionAborted} {
		total += d.Attempts[s]
	}
	if total > 0 {
		rate := float64(d.Attempts[store.Succeeded]) / float64(total)
		d.SuccessRate = &rate
	}
	return d, nil
}

func (h *handler) serveDashboard(w http.ResponseWriter, r *http.Request, p Principal, path string) bool {
	if path != "/api/v1/dashboard" && path != "/api/v1/metrics" {
		return false
	}
	op := ReadDashboard
	if path == "/api/v1/metrics" {
		op = ReadMetrics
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
	if r.URL.RawQuery != "" {
		fail(w, 400, "invalid", "invalid query")
		return true
	}
	d, err := CollectDashboard(r.Context(), h.backend, time.Now())
	if err != nil {
		backendError(w, err)
		return true
	}
	if op == ReadMetrics {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = fmt.Fprint(w, FormatMetrics(d))
	} else {
		writeJSON(w, 200, d)
	}
	return true
}
