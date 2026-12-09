package management

import (
	"context"
	"github.com/alandtsang/cronkit"
	"github.com/alandtsang/cronkit/store"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type dashboardFake struct {
	fakeBackend
	now time.Time
}

func (b *dashboardFake) ListJobs(context.Context) ([]store.JobConfig, error) {
	return []store.JobConfig{{Enabled: true}, {Enabled: false}}, nil
}
func (b *dashboardFake) ListInstances(context.Context) ([]cronkit.InstanceInfo, error) {
	return []cronkit.InstanceInfo{{Instance: store.Instance{State: store.Online}}, {Offline: true}, {Instance: store.Instance{State: store.Draining}}}, nil
}
func (b *dashboardFake) ListExecutions(context.Context, store.ExecutionQuery) (store.ExecutionPage, error) {
	return store.ExecutionPage{Items: []store.Execution{{State: store.Succeeded, StartedAt: b.now}, {State: store.Failed, StartedAt: b.now.Add(-time.Hour)}, {State: store.Skipped, StartedAt: b.now.Add(-2 * time.Hour)}, {State: store.Succeeded, StartedAt: b.now.Add(-8 * 24 * time.Hour)}}}, nil
}
func (b *dashboardFake) GetExecution(context.Context, string) (store.Execution, error) {
	return store.Execution{}, store.ErrNotFound
}
func TestDashboard(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	b := &dashboardFake{now: now}
	d, err := CollectDashboard(context.Background(), b, now)
	if err != nil || d.Jobs != 2 || d.Enabled != 1 || d.Online != 1 || d.Offline != 1 || d.Draining != 1 || d.SuccessRate == nil || *d.SuccessRate != 0.5 || d.Trend[6].Attempts != 3 || d.Truncated {
		t.Fatal(d, err)
	}
	m := FormatMetrics(d)
	if !strings.Contains(m, "cronkit_sampled_success_ratio 0.5") || !strings.Contains(m, `cronkit_sampled_attempts{state="success"} 1`) {
		t.Fatal(m)
	}
}
func TestDashboardRoutes(t *testing.T) {
	for _, path := range []string{"/api/v1/dashboard", "/api/v1/metrics"} {
		for _, role := range []Role{Viewer, Role("unknown")} {
			h, err := NewHandler(&dashboardFake{now: time.Now().Add(-time.Minute)}, Options{Authenticate: auth(role)})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			want := 200
			if role != Viewer {
				want = 403
			}
			if w.Code != want {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
}
