# Roadmap

Milestones describe intended capabilities, not completed work.

## v0.1 — embeddable core

- [x] Define local `JobDefinition`, `JobInfo`, and sentinel errors
- [ ] Persisted `JobConfig` and `JobKey` (deferred to v0.2)
- [x] Implement Manager start/shutdown and registry
- [x] Wrap robfig/cron/v3 and expose next run time
- [ ] Standalone schedule preview (deferred)
- [x] Support local trigger, pause/resume, schedule update
- [x] Implement Memory Store/Locker and execution state machine
- [x] Add baseline unit and race tests

**Exit:** one Go process can register a handler, manage its schedule, trigger it manually, and query executions without panics or data races.

## v0.2 — distributed persistence

- [ ] Define and implement atomic Store queue contracts
- [ ] Add migrations, MySQL Store, config revisions, durable history
- [ ] Add MySQL lease locker and Redis lease locker
- [ ] Add scheduled-trigger deduplication and workers claiming via leases
- [ ] Add cluster configuration reconciliation and instance heartbeats
- [ ] Add crash recovery and explicit uncertain execution outcomes
- [ ] Add containerized MySQL / Redis integration and fault tests

**Exit:** competing instances cannot create duplicate persisted scheduled triggers; required locks are fail-closed; stale workers cannot complete a claimed request.

## v0.3 — management surface

- [ ] Implement versioned HTTP API and OpenAPI description
- [ ] Embed React management UI, support configurable base path
- [ ] Add user-provided auth/authz hooks and audit trail
- [ ] Add Prometheus metrics, structured logs, tracing hooks
- [ ] Add configuration and operations docs

**Exit:** authenticated operators can inspect, trigger, pause/resume and update jobs, view history and instances.

## v1.0 — production hardening

- [ ] Contract tests for every Store/Locker implementation
- [ ] Multi-instance race, failover, clock skew, lease-loss testing
- [ ] Backward-compatible documented public interfaces
- [ ] Load test and retention/cleanup benchmarks
- [ ] Release notes, examples, security and upgrade docs

## Deferred

- Leader-only scheduling mode
- Independent multi-project control plane
- Misfire catch-up and full replay policies
- DAG execution and remote scripting
