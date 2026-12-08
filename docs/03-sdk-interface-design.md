# 03 — Proposed SDK interfaces

> Illustrative Go contracts; the implementation and final API may evolve before v1.0.

## Identity and registration

```go
type JobKey struct {
    Namespace string
    Name      string
}

type JobHandler func(context.Context) error

type JobDefinition struct {
    Name        string
    DisplayName string
    Description string
    Schedule    string
    Timezone    string
    Enabled     bool
    Tags        []string
    Timeout     time.Duration
    Concurrency ConcurrencyPolicy
    Lock        LockConfig
    Retry       RetryPolicy
    Handler     JobHandler
}
```

A registration is a code capability declaration. A persisted JobConfig carries runtime changes (schedule, enabled, timezone, policies, version); restart must not overwrite previously edited configs.

## Manager

```go
type Manager interface {
    Register(JobDefinition) error
    Start(ctx context.Context) error
    Shutdown(ctx context.Context) error

    ListJobs(ctx context.Context, f JobFilter) (Page[JobInfo], error)
    GetJob(ctx context.Context, name string) (*JobInfo, error)
    Trigger(ctx context.Context, name string, opt TriggerOptions) (*TriggerResult, error)
    Pause(ctx context.Context, name string) error
    Resume(ctx context.Context, name string) error
    UpdateJob(ctx context.Context, name string, p JobConfigPatch) error

    ListExecutions(ctx context.Context, f ExecutionFilter) (Page[Execution], error)
    GetExecution(ctx context.Context, executionID string) (*Execution, error)
}
```

`TriggerOptions` should include a trusted requesting principal, optional target instance, an idempotency key, and an audited reason. Manual trigger returns acceptance and an execution/trigger identifier, not synchronous completion.

## Locker lease

```go
type Locker interface {
    Acquire(ctx context.Context, key string, opt AcquireOptions) (Lease, error)
}

type Lease interface {
    Key() string
    Token() string
    Renew(ctx context.Context, ttl time.Duration) error
    Release(ctx context.Context) error
}
```

Expected typed errors: `ErrLockHeld`, `ErrLockLost`, `ErrLockerUnavailable`. A provider must ensure release/renew are ownership-checked and document whether fencing numbers are supported.

## Store composition

```go
type Store interface {
    JobStore
    TriggerStore
    ExecutionStore
    InstanceStore
    AuditStore
}
```

`TriggerStore` must expose atomic operations such as `Enqueue`, `Claim`, `RenewClaim`, `Complete`, and `RecoverExpiredClaims`. Avoid asking callers to coordinate multiple independent writes to simulate a transaction.

`JobStore` should support `CreateIfAbsent`, `Get`, `List`, and optimistic `Update(expectedVersion)`.

`ExecutionStore` should support paged queries and guarded state transitions.

## Policy choices

Concurrency: `allow`, `forbid`, `queue`; `replace` is deferred because Go cancellation is cooperative.

Failure recovery: default manual inspection for ambiguous failures; opt-in automatic replay only for idempotent business handlers.

## HTTP embedding

The planned integration point is `manager.HTTPHandler(opts ...HTTPOption) http.Handler`, with host-owned authentication/authorization and explicit base-path configuration.

## Package management

Target Go module path: `github.com/alandtsang/cronkit`. Keep implementation under `internal/`, publish only stable extension interfaces and domain model types.

## Minimum Go version

Target Go 1.19. Generics and embed are available; use a provider-neutral Logger interface instead of log/slog. Avoid post-1.19 standard-library APIs and pin compatible dependencies. Actual compatibility requires compilation and tests of the implementation.
