package management

import (
	"fmt"
	"github.com/alandtsang/cronkit/store"
	"strings"
)

// FormatMetrics exposes namespace-wide gauges, not process-local counters.
// Scrape only one endpoint per namespace or deduplicate in the monitoring system.
func FormatMetrics(d Dashboard) string {
	var b strings.Builder
	gauge := func(name string, value int) { fmt.Fprintf(&b, "# TYPE %s gauge\n%s %d\n", name, name, value) }
	gauge("cronkit_jobs", d.Jobs)
	gauge("cronkit_jobs_enabled", d.Enabled)
	gauge("cronkit_instances", d.Instances)
	gauge("cronkit_instances_online", d.Online)
	gauge("cronkit_instances_offline", d.Offline)
	gauge("cronkit_instances_draining", d.Draining)
	truncated := 0
	if d.Truncated {
		truncated = 1
	}
	gauge("cronkit_dashboard_truncated", truncated)
	fmt.Fprintln(&b, "# TYPE cronkit_sampled_attempts gauge")
	for _, s := range []store.ExecutionState{store.Running, store.Succeeded, store.Failed, store.TimedOut, store.Skipped, store.ExecutionAborted, store.ExecutionLost} {
		fmt.Fprintf(&b, "cronkit_sampled_attempts{state=%q} %d\n", s, d.Attempts[s])
	}
	if d.SuccessRate != nil {
		fmt.Fprintf(&b, "# TYPE cronkit_sampled_success_ratio gauge\ncronkit_sampled_success_ratio %g\n", *d.SuccessRate)
	}
	return b.String()
}
