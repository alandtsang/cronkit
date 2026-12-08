// Package store defines the durable scheduling contracts. It is independent
// of the local cronkit Manager and does not register executable handlers.
package store

import "time"

type JobKey struct {
	Namespace string
	Name      string
}

type ConcurrencyPolicy string

const (
	Forbid ConcurrencyPolicy = "forbid"
	Allow  ConcurrencyPolicy = "allow"
	Queue  ConcurrencyPolicy = "queue"
)

// JobConfig contains serializable configuration only. Durations are Go
// durations; providers must preserve their precision or reject unsupported values.
type JobConfig struct {
	Key         JobKey
	Schedule    string
	Timezone    string
	Enabled     bool
	Version     uint64
	Timeout     time.Duration
	Concurrency ConcurrencyPolicy
	Retry       RetryConfig
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type RetryConfig struct {
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	Exponential    bool
	Jitter         float64
}

type TriggerType string

const (
	Scheduled TriggerType = "scheduled"
	Manual    TriggerType = "manual"
)

type TriggerState string

const (
	Pending   TriggerState = "pending"
	Claimed   TriggerState = "claimed"
	Completed TriggerState = "completed"
	Cancelled TriggerState = "cancelled"
	Lost      TriggerState = "lost"
)

// Trigger represents one logical request across all retry attempts.
// DedupKey is immutable and scoped to Job.Namespace.
type Trigger struct {
	ID             string
	Job            JobKey
	Type           TriggerType
	State          TriggerState
	DedupKey       string
	ConfigVersion  uint64
	RequestedBy    string
	TargetInstance string
	ScheduledAt    time.Time
	AvailableAt    time.Time
	CreatedAt      time.Time
	Attempt        int
}

type Claim struct {
	Trigger    Trigger
	Execution  Execution
	Owner      string
	Token      string
	LeaseUntil time.Time
}

type ExecutionState string

const (
	Running          ExecutionState = "running"
	Succeeded        ExecutionState = "success"
	Failed           ExecutionState = "failed"
	TimedOut         ExecutionState = "timeout"
	Skipped          ExecutionState = "skipped"
	ExecutionAborted ExecutionState = "cancelled"
	ExecutionLost    ExecutionState = "lost"
)

type Execution struct {
	ID            string
	TriggerID     string
	Job           JobKey
	Attempt       int
	ConfigVersion uint64
	InstanceID    string
	State         ExecutionState
	StartedAt     time.Time
	FinishedAt    time.Time
	Error         string
}

type InstanceState string

const (
	Online   InstanceState = "online"
	Draining InstanceState = "draining"
)

type Instance struct {
	Namespace   string
	ID          string
	Hostname    string
	State       InstanceState
	Jobs        []string
	HeartbeatAt time.Time
}
