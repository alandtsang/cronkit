# Transaction and distributed invariants

| ID | Contract | Required regression |
|---|---|---|
| C01 | Namespace/dedup uniqueness; sameRequest unchanged | 100 concurrent same key -> one ID; 100 distinct -> 100 IDs; mismatched request conflicts; PK collision not false success |
| C02 | One claim per attempt; atomic running execution | Multi-worker competing claims, rollback after insert/update failure |
| C03 | Config CAS and version validation | Concurrent updates, stale enqueue/claim, version increment |
| C04 | Pause/resume and existing dedup precedence | Pause races, stale pending cancellation, pre-handler revalidation |
| C05 | No new claim after draining commit | Barrier-controlled claim/drain/heartbeat interleavings |
| C06 | Claim token, state and DB-time expiry | Wrong token, expired token, renew/complete/recover races |
| C07 | Forbid job lease and fail-closed entry | Both lockers, contention, dependency outage, renewal loss |
| C08 | Retry same trigger, distinct sequential attempts | Retry limit, backoff, config change, no retry after lost |
| C09 | Recovery atomic lost state/history | Worker kill, expired claim, concurrent recovery |
| C10 | Unknown commit is not known rollback | Inject transport/commit errors; no blind replay |
| C11 | Persistence and namespace isolation | Restart, pending backlog, cross-namespace attempts |
| C12 | Compatibility | Go 1.19, existing constructors/interfaces, management and custom providers |

Use real MySQL transactions with deterministic barriers and bounded deadlines; avoid relying solely on sleeps or mock SQL. Check database rows, returned IDs, errors and handler-entry evidence separately. Preserve existing lock ordering where possible; document changes. Lease loss cancels finalization before handler cancellation; keep renewers alive until completion. Context cancellation is cooperative; no exactly-once external effects, no absolute guarantee of non-overlap after lease loss. Business handlers need idempotency/fencing as appropriate. Pause is not an atomic barrier against already-admitted handler execution. See [durable contract](../11-durable-store-contract.md) and [lease safety](../23-lease-safety.md).
