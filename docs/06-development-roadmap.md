# 06 — Implementation roadmap and acceptance

See [../ROADMAP.md](../ROADMAP.md) for milestone checklists.

## Recommended order

1. Freeze identity, registration and lifecycle contracts.
2. Implement single-instance scheduler/executor with memory providers.
3. Introduce Store atomic transactions and persistent execution attempts.
4. Add durable queue, claim lease recovery, dedup and config reconciliation.
5. Add MySQL/Redis Locker contract suites and multi-instance tests.
6. Add API, UI and secure operations.
7. Harden observability, retention, upgrades and releases.

## Milestone gates

**v0.1:** register/list/update/pause/resume/manual invoke locally; unit and race tests.

**v0.2:** persist config/history; ten replicas scheduling the same instant create one durable scheduled trigger; one claim owner per request; no fail-open locking; failover is explicitly documented and tested.

**v0.3:** authenticated operational UI can manage jobs and inspect history; HTTP client receives `202` for accepted asynchronous requests and `409` for config conflicts.

**v1.0:** contract tests, fault injection, performance baseline, migration compatibility and stable public API.

## Suggested GitHub workflow

- Issues grouped by milestone and architecture dependency.
- One PR per bounded feature, each with tests and corresponding docs changes.
- CI: formatting, vet, unit, race and optional container-backed integration tests.
- Avoid committing broken placeholder Go packages solely to fill target layout.

## Known design risks

- Nominal scheduled-time capture when using robfig/cron across replicas.
- Claim lease vs execution lease and partial commit recovery.
- Cancelled handlers remaining active after timeout/lease loss.
- Redis failover behavior, MySQL clock/transaction contention.
- API auth integration and avoiding sensitive execution result leakage.
