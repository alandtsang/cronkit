# Durable Store contract (v0.2)

The new store package is independent of the v0.1 local ExecutionStore. No existing Manager behavior changes in this PR. No provider or distributed runtime is implemented yet.

## Identity and time

Job identity is namespace plus name. Trigger and execution IDs are opaque, globally unique strings supplied by the enqueue caller and claim provider respectively. Instance IDs are fresh per process. Provider clocks assign persisted timestamps and decide lease expiry. Use UTC microsecond timestamps; reject unsupported precision rather than silently changing identity. Dedup keys use length-prefixed SHA-256 input and distinct scheduled/manual prefixes. Scheduled identity excludes configuration version; a schedule edit cannot create a second request for the same job and nominal instant.

## Atomic operations

- CreateJob returns existing configuration unchanged on duplicate key. UpdateJob uses CAS; no handler code is stored.
- Enqueue accepts only pending, attempt-zero requests. Check dedup first; matching logical identity returns existing request. For manual keys, mismatched job/type/target is a conflict. For scheduled keys, the same job and instant are the same request even after config changes. New requests require matching enabled configuration.
- Claim selects available pending requests for the namespace, advertised job names and target instance. Empty job list selects nothing. Verify current config version and enabled state in the transaction; invalidate stale pending requests instead of running them. Increment attempt, assign unique claim token and execution ID, and insert running history atomically. No handler runs inside a transaction.
- Renew and Complete require matching namespace, trigger ID, token, claimed state and unexpired lease. Complete accepts terminal execution states other than lost; recovery owns lost transitions. Retry is allowed only for failed outcomes with nonnegative delay, remaining configured attempts and current enabled configuration; otherwise finalize without retry when configuration is stale. Retry retains the logical trigger ID and creates a new execution only at next claim.
- CancelPending rejects claimed requests. RecoverExpired marks both trigger and attempt lost in bounded batches; no automatic retry.
- Execution history pagination uses a deterministic unique ordering and opaque cursor. Providers document limits and retention; do not delete dedup evidence with history indiscriminately.
- Instance heartbeat updates only existing process IDs. Draining instances must not claim new work.

## Failure semantics

A transport failure can occur after commit. Enqueue retries must reuse the same dedup key. A claim response lost in transit is recovered by lease expiry. A failed completion response is not evidence that side effects failed; query durable state and never blindly rerun. The claim lease and job execution lease are separate. Claim admission is not an atomic guarantee against configuration edits after claim; the runtime must revalidate before handler entry and document the remaining race.

## Next steps

MySQL 8 migrations, provider implementation and provider contract tests will establish the executable semantics. Audit, retention APIs, distributed cancellation and exact nominal scheduling integration remain future work. The local retry callback is not serializable; durable retry config contains data only.
