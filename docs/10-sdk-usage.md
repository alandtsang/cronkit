# SDK usage (v0.1 candidate)

Use New, NewWithStore, NewWithLocking or NewWithOptions. Register requires Enabled=true to run. Start enables admission; Shutdown permanently closes the manager. Its context bounds waiting, not the lifetime of an uncooperative handler.

## Runtime operations

GetJob and ListJobs expose schedule/version/next execution. Pause and Resume affect future admission. UpdateSchedule requires the current version from GetJob. Trigger returns a local execution ID and may return ErrBusy with a recorded skipped execution. ListExecutions includes retained history and active/pending attempts; order is not guaranteed. CancelExecution cancels one attempt, not an entire trigger chain.

## Capacity and retry

Options.MaxWorkers defaults to 32; MaxQueueSize defaults to 1000 and covers queued work and delayed retries. Forbid skips overlapping work; Allow permits overlap and bypasses job leases; Queue serializes locally and waits for capacity. Remote lease contention skips, even with Queue. Pause, schedule update and shutdown cancel pending work.

RetryPolicy.MaxAttempts includes the first attempt; zero disables retries. Set InitialBackoff to a positive duration when retrying. Exponential doubles delay up to MaxBackoff (zero means no explicit cap); Jitter reduces delay by a random fraction. Only returned errors are eligible, not panics, timeouts, cancellation or lease loss. Retryable must return promptly and be concurrency-safe. Use retries only for idempotent operations.

## Lease guarantees

Memory locker is shared only within one process. Multiple managers must share the same locker and namespace to coordinate. A lease is renewed until the handler returns, including after cancellation. Lease loss requests cancellation; it cannot forcibly stop a goroutine or prevent stale external writes. No exactly-once guarantee. Custom providers must honor context deadlines and ownership tokens.

## Extensions

Options.Middleware wraps the handler synchronously, first configured outermost. ExecutionFromContext exposes attempt metadata. Middleware must call next synchronously at most once. Observer and Logger callbacks receive best-effort events serially outside the manager mutex; overflow drops events and increments Stats.DroppedEvents. Callbacks must return promptly and must not synchronously call Shutdown. Always close managers to drain observers.

## Verification

Run gofmt on changed Go files, go vet ./..., and go test -race ./.... CI targets Go 1.19.13 and stable. State and IDs are local, and pending work is lost on restart. The design documents describe future capabilities.
