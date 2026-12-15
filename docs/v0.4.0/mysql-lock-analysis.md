# MySQL lock and SQL analysis

Source at v0.3.0: [triggers](../../store/mysql/triggers.go), [claims](../../store/mysql/claims.go), [completion](../../store/mysql/completion.go), [jobs](../../store/mysql/jobs.go), [instances](../../store/mysql/instances.go), [transactions](../../store/mysql/store.go), [executor](../../durable_executor.go).

All Store transactions explicitly use READ COMMITTED. Keep isolation and durability settings unchanged.

## Enqueue (PR44)
Current job X lock -> dedup lookup -> enabled/version check -> INSERT -> read back. Candidate job FOR SHARE; config writes retain X lock. Unique(namespace,dedup_key) remains authoritative. Concurrent requests can both miss dedup lookup. On confirmed duplicate-key error, reread by namespace/dedup key and compare sameRequest; never treat unrelated primary-key collisions as success. Preserve existing-request precedence over disabled/stale checks. Handle concurrent insertion, rollback and collision explicitly; no INSERT IGNORE. Driver-neutral error classification design required; do not assume all errors are duplicates. Test same/different keys, same key different parameters, PK collision, concurrent pause/update and ambiguous commit.

## Claim (PR45/46)
Current order: instance X -> pending trigger X via SKIP LOCKED -> job X -> update trigger -> read back -> insert execution -> read started_at. Instance and job read locks independently become FOR SHARE candidates. Heartbeat/draining and config mutations retain X. Trigger remains X; claim and execution insert remain atomic. Draining commits only after prior shared-lock claims finish; subsequent claims rejected. Stale/disabled pending trigger cancellation remains atomic. Measure heartbeat/config writer latency and starvation. Enqueue job->trigger vs Claim instance->trigger->job can still deadlock. Complete retry path trigger->job also relevant. No blanket automatic retry: only confirmed server rollback (1213), bounded, replay-safe callbacks, reset outputs; never retry unknown commit or transport errors.

## Round trips (PR47)
Normal new Allow task: Enqueue 4 SQL, Claim 7, Executor 2 GetJob, Complete 4 =17 excluding transaction control and ancillary work. Candidate reductions are not commitments. Preserve exact persisted timestamps, microsecond precision and database clock. Combining clock read with locking SELECT may sample time before lock acquisition; do not weaken expiry checks. Keep final conditional lease update and token/state validation. Claim config snapshot may replace first GetJob only with compatible optional capability; retain pre-handler revalidation. No generic MySQL INSERT RETURNING assumption.

## Claim scan (PR48)
Existing indexes ix_claim(namespace,state,available_at,id), ix_claim_job(namespace,job_name,state,available_at,id), ix_expiry(namespace,state,lease_until,id). Query filters available_at, target_instance (empty or current), job IN, ordered available_at/id, LIMIT 1 SKIP LOCKED. Diagnose actual rows examined, sorting, empty queue and targeted backlog before adding index. Candidate target_instance index may increase write cost or require merge/sort. Preserve selection semantics; do not run mutating EXPLAIN ANALYZE against production. Measure on isolated fixture.

## PR43 measured evidence

See [final report](observability-final.md): roughly 3998 waits per 1000 tasks, median cumulative lock time A 463.098s, B 410.757s, C 411.485s. Pool waits and physical buffer reads zero. Prioritize PR44 job lock, PR45 instance lock, PR46 job lock independently; collect producer/consumer phase-specific lock deltas and statement evidence. PR47 remains conditional on round-trip measurements and clock/lease invariants. Global counters cannot identify individual lock owners.
