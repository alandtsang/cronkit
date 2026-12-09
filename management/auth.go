package management

import "net/http"

type Role string

const (
	Viewer   Role = "viewer"
	Operator Role = "operator"
	Admin    Role = "admin"
)

type Principal struct {
	ID   string
	Role Role
}

type Operation string

const (
	ReadJobs        Operation = "jobs.read"
	ReadDashboard   Operation = "dashboard.read"
	ReadMetrics     Operation = "metrics.read"
	ReadAudit       Operation = "audit.read"
	PreviewSchedule Operation = "schedules.preview"
	ReadExecutions  Operation = "executions.read"
	ReadInstances   Operation = "instances.read"
	UpdateJob       Operation = "jobs.update"
	PauseJob        Operation = "jobs.pause"
	ResumeJob       Operation = "jobs.resume"
	TriggerJob      Operation = "jobs.trigger"
)

// Authenticate must derive identity from trusted host authentication.
type Authenticate func(*http.Request) (Principal, error)

// Authorize can further restrict the built-in role policy.
type Authorize func(*http.Request, Principal, Operation) bool

func permits(p Principal, op Operation) bool {
	switch op {
	case UpdateJob, ReadAudit:
		return p.Role == Admin
	case PauseJob, ResumeJob, TriggerJob:
		return p.Role == Operator || p.Role == Admin
	}
	return (op == ReadJobs || op == ReadExecutions || op == ReadInstances || op == PreviewSchedule || op == ReadDashboard || op == ReadMetrics) && (p.Role == Viewer || p.Role == Operator || p.Role == Admin)
}
