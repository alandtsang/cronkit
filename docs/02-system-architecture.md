# 02 — System architecture

## Component boundaries

```text
Client -> SDK / HTTP API / Embedded UI
                |
        Manager + Registry
                |
          Config Reconciler
                |
          Cron Scheduler -------- Manual Trigger
                \                  /
                 Persistent Trigger Queue
                           |
                   Dispatcher + Workers
                           |
                     Execution Engine
                    /       |       \
                 Locker  History   Observer
                           |
                    Go Job Handler
```

**Scheduler:** a thin robfig/cron/v3 adapter calculates due times; it must not run business handlers directly in distributed mode.

**Manager/Registry:** stores code-registered handlers in-memory keyed by `(namespace, job_name)`; maps them to persisted runtime configuration.

**Reconciler:** converges local entries to persisted configuration. Database is authoritative; poll by version and optionally use lossy Pub/Sub solely for low-latency hints.

**Dispatcher/Workers:** schedule and manual requests share a durable Store-backed trigger queue. Workers claim compatible jobs, never hold DB transactions while invoking handlers.

**Executor:** checks job existence, current config, concurrency policy and lease ownership, persists state, invokes handler with context, recovers panics, finalizes attempts.

**Providers:** Storage holds configuration, trigger state, execution history, instances and audits; Locker provides leases independently. Both must have contract tests.

## Modes

1. Local: Memory Store + Memory Locker for single-process tests/demo.
2. Distributed v0.2: per-instance schedulers plus persisted trigger deduplication, workers and distributed lock.
3. Future: elected scheduler leader, optional remote control plane; preserve same Executor contracts.

## Lifecycle

Start: validate provider capabilities -> register handlers/defaults -> hydrate runtime config -> register instance -> start reconciliation/heartbeat/workers -> start cron scheduler -> ready.

Shutdown: mark draining -> stop scheduling/claiming -> allow active handlers to finish with leases renewing -> cancel on deadline -> stop heartbeat -> close owned resources only.

## Operational invariants

- Never turn database outage into an untracked direct execution.
- Do not confuse lock ownership with scheduled-trigger uniqueness.
- Cross-replica pause/update can be eventually reflected in local cron entries, but execution must revalidate configuration before side effects.
- Persist times in UTC; calculate schedules with specified IANA zone.
- `robfig/cron` entry IDs have process-local meaning only.
- For duplicate schedule events, use a canonical UTC scheduled instant, **not** worker callback arrival time.

## Decision records needed before distributed implementation

- How exact nominal scheduled instants are captured by the cron adapter.
- Whether a cluster-wide job lock is required for each concurrency policy.
- How a trigger's immutable config version is handled after edits.
- What state transitions are possible after lease expiration and ambiguous side effects.
