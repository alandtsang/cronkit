# Changelog

## Unreleased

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
