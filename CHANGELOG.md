# Changelog

## Unreleased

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
