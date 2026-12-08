# 04 — Persistence and database design

## Storage responsibility

Store persists job config, scheduled/manual trigger queue, execution attempts, instance liveness, and operator audits. Locker is separate: MySQL can use a lease table; Redis may serve as an alternative lock provider while trigger history remains in MySQL.

MySQL 8 is the first production target. `database/sql` is the preferred integration layer; SQLite and Memory are optional substitutes with documented capability constraints.

## Logical tables

| Table | Primary identity | Purpose |
| --- | --- | --- |
| `cron_jobs` | `(namespace, job_name)` | Runtime schedule/policies/config version |
| `cron_triggers` | trigger ID; unique `(namespace, dedup_key)` | Durable requests and claim leases |
| `cron_executions` | execution ID; unique `(trigger_id, attempt)` | Individual attempts and outcome |
| `cron_instances` | instance ID | Heartbeat, drain state, registered job availability |
| `cron_locks` | lock key | MySQL execution lease and fencing counter |
| `cron_audit_logs` | log ID | Management mutations and operator identity |

## Column groups

`cron_jobs`: namespace, job_name, display_name, description, cron expression, IANA timezone, enabled, timeout_ms, concurrency_policy, lock_config JSON, retry_config JSON, tags JSON, config version, created/updated timestamps and actor.

`cron_triggers`: id, namespace, job_name, type (scheduled/manual/retry), state, dedup key, requested_by, target_instance, config_version, scheduled_at, available_at, claimed_by, claim_token, lease_until and timestamps.

`cron_executions`: id, trigger_id, namespace, job_name, trigger_type, instance_id, claim_token, state, attempt, config_version, scheduled/queued/started/finished_at, duration_ms, error and sanitized result.

`cron_instances`: instance_id, namespace, hostname, application version, status, last heartbeat, registered jobs (may require a separate mapping table at scale).

`cron_locks`: lock_key, owner, unique token, expiration, monotonic fencing_token, timestamps.

## Indexes / atomicity

- Unique `(namespace, job_name)` on configs.
- Unique `(namespace, dedup_key)` on triggers. Scheduled key is derived from canonical `namespace/job/scheduled_at_utc`; manual keys are unique request IDs or caller-supplied idempotency tokens.
- Index `(namespace, status, available_at)` for pending claims.
- Index `(status, lease_until)` for expired claims.
- Index `(namespace, job_name, created_at)` for history.
- Claim requires a short database transaction with `SELECT ... FOR UPDATE SKIP LOCKED` (MySQL 8) and token-guarded updates. Do not hold the transaction while a handler runs.
- Finalize execution and trigger state atomically, including retry creation when possible.
- Use compare-and-swap config version for updates; reject conflicts.
- Database timestamps use UTC `DATETIME(6)`; time source for MySQL leases is the database clock.

## Retention and uncertainty

Retain execution history for a configurable period (e.g. 30 days); delete in bounded batches. Keep dedup tombstones at least as long as supported replay/retry windows; do not blindly tie them to the execution retention duration.

Crash after externally successful side effects but before finalization may lead to an `unknown/lost` state. Preserve evidence and avoid unconditional auto-retries.

## Migration work

Implement explicit numbered migration files in v0.2, with integration tests for forward migration and update/claim transactional behavior. This document defines a logical schema, not deployed SQL migrations.
