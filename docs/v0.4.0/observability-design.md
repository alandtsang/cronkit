# Operation observability (PR43 candidate)

Inventory existing Observer APIs before implementation; prefer compatible optional extension. No mandatory Prometheus/OTel dependency. Default disabled/noop. Proposed event: operation (bounded enum), duration, result (bounded enum). Optional transaction phase and retry counters. Store operations Enqueue, Claim, Complete, RenewClaim, RecoverExpired, GetJob, UpdateJob, Heartbeat; executor Handler and AcquireLease; worker no-work and scheduler enqueue lag.

Measure operation duration including pool acquisition; transaction duration separately. DB.Stats provides pool wait deltas, not individual SQL lock latency. Performance Schema supplies server-side evidence. Queue wait = persisted available_at to started_at (distinguish scheduled lag and retry); attempt duration = persisted started_at to finished_at, not handler-only duration. Record no-work separately from errors; cancelled stale trigger may return no-work.

Callbacks outside database locks, concurrency-safe, panic isolated, no unbounded queue, no raw error text/IDs as metric labels. Document synchronous callback latency and require nonblocking consumer; never hold lease-critical path on arbitrary blocking callback without explicit design. No observer error changes task outcome. Bounded metrics and no secrets.

Candidate overhead targets <=3% disabled, <=5% lightweight enabled, measured with matched repetitions. Tests: nil observer, concurrent events, panic, result classification, rollback/commit unknown, retry counts, no-work, race detector. Go 1.19 compatibility. Names and API finalized in PR43.
