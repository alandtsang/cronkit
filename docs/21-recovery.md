# Recovery and safety increment

Every running durable manager performs one bounded recovery batch at startup and every five seconds by default. RecoveryBatch defaults to 100 (maximum 1000). The existing Store contract atomically marks expired claims and executions lost; no automatic retry of uncertain side effects. Multiple recovery workers rely on provider transaction isolation and SKIP LOCKED.

Workers gate new claims on the last successful heartbeat using local monotonic elapsed time, and check again after claim. A stale claim is left for recovery. Successful heartbeat restores admission. This is a local gate, not a database-side heartbeat fence. Running handlers continue to rely on their leases.

The executor checks configuration again after job lock acquisition, rejects slow acquisition/claim renewal, bounds persisted error text, and catches provider panics during completion/release. The final configuration check is not atomic with handler entry. Existing renewal stops before completion; the store's token and expiry check prevents stale completion, but a slow completion may still become lost. Full renewal-through-completion coordination, watchdog deadlines for stalled goroutines, provider panic handling outside these paths, and authoritative admission fencing remain future work. Cancellation is cooperative, and no exactly-once guarantee is made.

Tests cover batch delegation, heartbeat boundary, error normalization and panic wrapper. Real database recovery and fault injection remain pending. No schema changes or new dependencies.
