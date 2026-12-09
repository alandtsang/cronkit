# Changelog

## Unreleased

## v0.3.0

### Added
- Versioned management HTTP API for DurableManager, host authentication and RBAC.
- CAS configuration editing, pause/resume, idempotent manual trigger and nominal schedule preview.
- Execution history/detail, instance health, MySQL audit persistence and cursor pagination.
- Seven-day sampled dashboard and Prometheus-compatible gauges.
- Embedded React/TypeScript Web UI with configurable mount prefix and no Node.js runtime requirement.
- Frontend bundle consistency CI and HTTP/MySQL acceptance tests.

### Fixed
- Cancel completion context before waking handlers on lease loss to prevent stale finalization.

### Limitations
- Management supports DurableManager, not local Manager. Host owns authentication, TLS and CSRF verification; custom browser CSRF header integration is not supplied.
- Audit and mutation are separate transactions; ambiguous outcomes require reconciliation. Dashboard samples at most 1000 attempts.
- No running execution cancellation, replay, reset, role-aware menu or automatic polling in the Web UI. OpenAPI is an initial route description, not a complete schema.
- Browser and real host security verification remain deployment responsibilities. No exactly-once guarantee.

## v0.2.0

### Added
- DurableManager, MySQL 8 store and embedded migrations.
- Persistent trigger queue, versioned configuration, execution history and instance heartbeats.
- MySQL fenced leases and Redis token-checked leases.
- Scheduled deduplication, manual idempotency keys, retries and expired claim recovery.
- Bounded deadlock retry for completion with an explicit driver classifier.
- Background provider panic isolation and real-service integration tests.
- Real InnoDB deadlock retry and minute-boundary scheduling acceptance tests.

### Limitations
- No exactly-once handler execution; lost attempts are not automatically replayed.
- Durable Queue/Replace concurrency, relative schedules, HTTP and Web UI are not implemented.
- Shutdown is cooperative; real failover/network partition and production reliability are not certified.
- Go 1.19 compatibility target; use a supported Go version for production.

## v0.1.0

### Added
- Embeddable scheduler and runtime job management.
- Local execution history and memory lease provider.
- Concurrency policies, bounded queue, cooperative cancellation and timeout.
- Opt-in retries with attempt history and backoff.
- Middleware, observers, logger and local statistics.
- Lease renewal, contention and loss regression tests.
- Automatic scheduling, configuration invalidation and observer overflow regression tests.
- Basic and advanced SDK examples.

### Limitations
- Local state only; no durable queue, distributed deduplication or crash recovery.
- No MySQL/Redis providers or HTTP/Web UI yet.
- Observer events are best effort; handler cancellation is cooperative.
