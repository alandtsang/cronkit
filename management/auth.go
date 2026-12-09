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
	ReadJobs       Operation = "jobs.read"
	ReadExecutions Operation = "executions.read"
	ReadInstances  Operation = "instances.read"
)

// Authenticate must derive identity from trusted host authentication.
type Authenticate func(*http.Request) (Principal, error)

// Authorize can further restrict the built-in role policy.
type Authorize func(*http.Request, Principal, Operation) bool

func permits(p Principal, op Operation) bool {
	return (op == ReadJobs || op == ReadExecutions || op == ReadInstances) && (p.Role == Viewer || p.Role == Operator || p.Role == Admin)
}
