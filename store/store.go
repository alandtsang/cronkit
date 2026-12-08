package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("cronkit/store: not found")
	ErrConflict     = errors.New("cronkit/store: conflict")
	ErrInvalid      = errors.New("cronkit/store: invalid argument")
	ErrClaimLost    = errors.New("cronkit/store: claim lost")
	ErrNoWork       = errors.New("cronkit/store: no eligible work")
	ErrUnavailable  = errors.New("cronkit/store: unavailable")
	ErrJobDisabled  = errors.New("cronkit/store: job disabled")
	ErrStaleConfig  = errors.New("cronkit/store: stale configuration")
)

// Store composes the durable capabilities required by distributed scheduling.
// Providers must be concurrency safe. All mutations are atomic; errors do not
// necessarily prove that a transaction failed to commit.
type Store interface {
	JobStore
	TriggerStore
	ExecutionStore
	InstanceStore
}

type JobStore interface {
	// CreateJob inserts version 1, or returns the existing configuration
	// without overwriting it. Provider assigns timestamps.
	CreateJob(context.Context, JobConfig) (JobConfig, error)
	GetJob(context.Context, JobKey) (JobConfig, error)
	// UpdateJob compares expectedVersion and increments it atomically.
	UpdateJob(ctx context.Context, config JobConfig, expectedVersion uint64) (JobConfig, error)
	ListJobs(ctx context.Context, namespace string) ([]JobConfig, error)
}

type ClaimRequest struct {
	Namespace  string
	InstanceID string
	Jobs       []string
	TTL        time.Duration
}

type Completion struct {
	Namespace   string
	TriggerID   string
	ClaimToken  string
	State       ExecutionState
	Error       string
	// RetryAfter is nil for a terminal outcome. Otherwise the same logical
	// trigger becomes pending with a new available time and no active claim.
	RetryAfter *time.Duration
}

type TriggerStore interface {
	// Enqueue checks current job version and enabled state atomically with
	// insertion. An existing matching dedup request is returned unchanged,
	// even if the job has since changed; incompatible reuse is ErrConflict.
	Enqueue(context.Context, Trigger) (Trigger, error)
	GetTrigger(ctx context.Context, namespace, id string) (Trigger, error)
	// Claim atomically selects eligible work and creates a running attempt.
	// Empty Jobs means no eligible jobs, not all jobs.
	Claim(context.Context, ClaimRequest) (Claim, error)
	RenewClaim(ctx context.Context, namespace, id, token string, ttl time.Duration) (time.Time, error)
	// Complete atomically finalizes the attempt and either terminates the
	// trigger or makes it pending for retry. Expired/stale tokens are rejected.
	Complete(context.Context, Completion) error
	// CancelPending only cancels pending requests; claimed work is a conflict.
	CancelPending(ctx context.Context, namespace, id string) error
	// RecoverExpired marks expired claims and their attempts lost atomically.
	// It never automatically retries uncertain side effects.
	RecoverExpired(ctx context.Context, namespace string, limit int) (int, error)
}

type ExecutionQuery struct {
	Namespace string
	JobName   string
	TriggerID string
	Limit     int
	// After is an opaque provider-issued cursor, empty for the first page.
	After string
}

type ExecutionPage struct {
	Items []Execution
	Next  string
}

type ExecutionStore interface {
	GetExecution(ctx context.Context, namespace, id string) (Execution, error)
	ListExecutions(context.Context, ExecutionQuery) (ExecutionPage, error)
}

type InstanceStore interface {
	// RegisterInstance inserts a fresh process identity; IDs must not be reused.
	RegisterInstance(context.Context, Instance) error
	// Heartbeat updates liveness and advertised handlers for an existing ID.
	Heartbeat(context.Context, Instance) error
	ListInstances(ctx context.Context, namespace string) ([]Instance, error)
}
