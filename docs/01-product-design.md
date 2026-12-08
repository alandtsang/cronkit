# 01 — Product design

## Positioning

CronKit is an embeddable Go task management component built around robfig/cron/v3. A host service registers named handlers and optionally supplies a persistent Store and a distributed Locker; it need not deploy a separate scheduling control plane.

## Personas and key workflows

- Developer: register a job, configure its defaults, integrate with existing HTTP server and logger.
- Operator: list jobs, preview next runs, trigger one job, pause/resume, change a schedule, inspect executions.
- Platform maintainer: deploy several replicas; select MySQL or Redis locking; observe health and recover failures.

## Functional requirements

| Capability | Core behavior | Version |
| --- | --- | --- |
| Registration and query | Stable namespace/name, metadata, next/last run, status | v0.1 |
| Manual dispatch | Async trigger with idempotency key, no schedule change | v0.1 local; v0.2 durable |
| Pause/resume | Persist enabled flag; no new scheduled runs | v0.1 local; v0.2 cluster |
| Dynamic update | Validate cron expression; optimistic config version | v0.1 local; v0.2 cluster |
| Concurrency | Allow, forbid, queue; replace deferred | v0.1/v0.2 |
| Distributed locking | Lease acquisition/renewal/release, fail closed | v0.2 |
| Trigger queue | Persist, dedup, claim, requeue, recover | v0.2 |
| History | State transitions, attempt, duration, error, instance | v0.1 local; v0.2 durable |
| Web management | Jobs, executions, instances, audit | v0.3 |
| Extensibility | Public Store/Locker/Observer contracts | v0.1/v0.2 |

## Consistency and operator expectations

- Manual dispatch returns **accepted**, not **completed**.
- Pause prevents future scheduled starts; existing running work is not implicitly killed.
- A handler is registered by application code. A DB row alone cannot make a handler executable.
- Manual operations are authenticated and audited. Disabled jobs reject manual trigger unless explicitly authorized.
- Instance-specific dispatch must not silently move to another instance.
- An accepted durable trigger survives ordinary process restarts. Business effects may be repeated after ambiguous failure unless the handler is idempotent.

## Initial non-goals

Multi-step workflows, DAGs, executing uploaded scripts, a mandatory control plane, and claims of exactly-once side effects.

## Success criteria

Small integration surface, deterministic lifecycle, inspectable failures, predictable distributed guarantees, and usable defaults without forcing Redis on MySQL-only deployments.
