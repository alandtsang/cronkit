# MySQL TriggerStore

Implements all seven TriggerStore methods. Enqueue serializes per job, checks existing dedup before config version and enabled state, and uses database time for initial availability. Caller-supplied AvailableAt is not used for initial enqueue. Scheduled keys must match the canonical helper; manual callers must use ManualDedupKey. Target mismatch is a conflict. Cross-job key or global ID collisions can return a driver duplicate-key error.

Claim uses READ COMMITTED, registered online instance state, caller-advertised job names (up to 1000), target filtering and SKIP LOCKED. The caller must supply its actual registered handlers; persisted advertised job JSON and heartbeat freshness are not yet enforced. Stale pending work is cancelled one row per call and returns ErrNoWork after commit. Claim and running execution creation are atomic. Running means claimed, not necessarily handler entry.

Renew and Complete check ownership after locking the trigger, using database time. Renew never shortens the lease. Complete atomically closes the attempt and clears ownership, optionally scheduling a retry if configuration is still current and attempts remain. Recovery marks expired claims lost, without automatic retry. Cancellation is pending-only and idempotent for cancelled requests.

Lock order can differ between enqueue (job then trigger insertion) and claim/completion (trigger then job); MySQL may detect deadlocks. No automatic transaction retry is implemented. Callers must distinguish ambiguous commit failures from definite rejection. No handler runs in these transactions. Claim leases do not replace execution locks.

Unit tests cover validation and identity only. Real MySQL tests must verify concurrent enqueue/claim, expiry, rollback, retry, deadlocks and migration compatibility before release. Execution history query API is the next PR.
