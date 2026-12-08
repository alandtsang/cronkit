# Durable scheduler

Each instance computes nominal calendar slots using robfig/cron Schedule.Next and enqueues the UTC instant with ScheduledDedupKey. The store, not the scheduler, enforces uniqueness. No leader is required. Default timezone is UTC; explicit IANA zones are supported, Local and relative @every are rejected. Instances need synchronized clocks and consistent timezone data. DST repeated wall times are distinct UTC instants.

Start loads persisted configurations for locally registered handlers. Disabled jobs are not scheduled. Config snapshots are static until restart in this PR; stale enqueue is rejected by the store. Dynamic reconciliation follows in PR 20. Scheduler shares manager cancellation and wait group.

MisfireGrace defaults to five seconds. A due slot within grace is emitted once per pass; older slots and intervening slots are skipped, with no historical catch-up. Enqueue failures are reported and not retried in this intermediate version. Sequential enqueue can delay other jobs; startup and clock jumps may miss slots. This is best-effort scheduling, not exactly-once delivery.

Tests exercise nominal phase, misfire and ten concurrent producers using an in-memory fake that models deduplication. Actual MySQL uniqueness, contention and end-to-end tests remain pending. No new dependencies.
