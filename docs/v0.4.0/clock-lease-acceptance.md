# Clock & Lease Reliability Acceptance — initial implementation

No production changes, no merge, no full performance replay. Tests use existing distributed integration CI. Results pending CI.

CL01/02 and DC04: latencyStore records monotonic elapsed API latency, 100 sequential successful operations per method (RecoverExpired empty scan). This is a diagnostic smoke, not matched baseline/candidate under concurrent Demo load; no transaction-only latency claim. Full DC04 remains open.
CL03–07: dedicated MySQL pool max open/idle 1, SET SESSION timestamp and verified UTC_TIMESTAMP(6), forward/backward claim renew, expiry, completion, recovery and terminal state. Session simulation, not global server jump. Backward jump can prolong real lease validity; forward jump can cause premature expiry. No external side effect safety guarantee.
CL08/12: MySQL lease renewal, takeover, increasing fencing epoch, stale owner rejection after backward jump. Redis expiry boundary test uses PEXPIREAT on unique key, not Redis clock jump. CL09 actual Redis clock jump remains open.
CL10: draining state cannot return online after time jump; existing claim/drain barrier evidence. CL11 existing scheduled dedup TestMySQLQueue; actual scheduler clock replay not covered.

## CL13 invariant evidence inventory (not final certification)
C01 TestMySQLQueue same-key concurrency; distinct/mismatch/PK collision evidence still to audit.
C02 TestMySQLQueue competing claims, TestClaimCommitBoundary atomicity; full fault matrix open.
C03/04 TestClaimFirstJobUpdateCommitBarrier, TestFinalPauseResumeVersion; remaining CAS and handler entry coverage audit.
C05 TestClaimFirstDrainingBarrier, TestFinalRecoveryAndDraining, new session clock test.
C06 new session clock test and TestMySQLRecovery; simultaneous renew/complete/recover race coverage open.
C07 TestMySQLLocker, TestRedisLocker, TestFinalDurableConcurrency; dependency outage and Redis clock tests open.
C08 retry limit/backoff/config-change evidence still to audit.
C09 TestFinalClaimRecoveryBarrier, TestFinalRecoveryAndDraining; worker kill evidence still to audit.
C10 TestClaimCommitBoundary and real deadlock tests; semantic injection not actual transport failure.
C11 restart/backlog/isolation evidence still to audit.
C12 Go 1.19 and existing CI; full compatibility audit pending.

CL14 initial report only. No claim of complete acceptance. Need CI logs, targeted concurrent matched latency experiment, actual isolated provider clock fault harness (including Redis), scheduler replay, fault/invariant review and mitigation design. Never modify host clock. Preserve raw wall timestamps; use monotonic local durations, do not treat monotonic time as shared clock. Fencing only protects external resources that enforce it. Joint merge and release remain NO-GO.

## CLR-2 implementation
CLR-1 5dd3ecf: seven checks passed, integration run 49534283145. Sequential P99 ms heartbeat 1.518, enqueue 2.853, claim 3.822, complete 2.435, renew 2.151, empty recovery 0.858.
- T01–05: unprivileged disposable MySQL and Redis containers, LD_PRELOAD test-only realtime offset shim, independent offsets bounded +/-600s, monotonic clocks untouched. Verify SQL UTC_TIMESTAMP and Redis TIME against unmodified Go process on every step; failure is a test failure, not a pass. This is provider process wall-clock injection, not kernel/NTP fault or proof that every internal clock source is intercepted. Image ABI compatibility and provider behavior pending CI. No production use.
- T06: ten expired-claim races, concurrent renew/complete/recover, final lost state; SKIP LOCKED may require subsequent recovery. Does not cover every live-lease interleaving.
- T07: replay nominal scheduled slots through actual dedup and enqueue; not a running scheduler clock rollback.
- T08: stale owner after Redis takeover and MySQL recovery; no actual worker process pause yet.
- T09: four matched runs A D D A, PR44 c6d33f9 baseline, current candidate, fresh Compose volumes, 400 tasks/run, four workers, 100 heartbeat and recovery calls. Enqueue is prefill, recovery is empty scan, not D1 Demo. No explicit proof all heartbeat samples overlap active claims; no external effects guarantee. Compare only same runner. Fail on any operation error or sample-count mismatch. DC04 pending results and scope review.
- T10: initial report, pending CI and risk review. Forward jump can expire a lease early, backward jump can prolong it; independent provider clocks can diverge. Stale token checks cannot fence arbitrary external side effects. Do not adjust host clock, do not clamp persisted timestamps. No merge or release approval.

## CLR-2 verified evidence / DC04 sign-off
Head 11b2bc1, provider workflow 49535399717 and integration 49535400339 passed; seven regular checks passed. Six provider offset checks (0/0,-120/0,-120/-120,-120/180,180/180,-120/-120), ten expired claim races, scheduled slot replay passed. Matched A D D A 1600 tasks, 7200 operation samples, no operation errors. Median of two per-run P99 ms B/D: heartbeat 43.732/20.761, claim 44.431/21.522, complete 15.137/11.507, renew 9.048/10.348, enqueue 7.719/9.171, empty recovery 1.122/1.782. DC04 PASS for bounded diagnostic scope; not production SLA, only two repetitions, prefill enqueue, overlap not measured, TTL 60s. No full D1 replay. Joint merge and release remain NO-GO.

## Closeout implementation
CC02 subprocess runs actual DurableManager with MySQL locker; parent SIGSTOP, recovers expired claim, SIGCONT, observes cooperative cancellation and Lost history. CC04 downstream SQL epoch CAS rejects stale and same-epoch replay (one write per epoch example, not general idempotency). Pending CI. CC01 actual scheduler wall-clock rollback and CC03 dual-provider manager behavior remain open. Go time.Now uses runtime/vDSO, so libc preload alone is insufficient evidence for scheduler injection. CC05 proposed mitigation: monitor provider time offset against local wall time with RTT bounds and local monotonic elapsed delta; alert on jumps/skew, preserve raw timestamps, stop new admissions on unhealthy clock only after explicit policy review, never infer cross-provider lease validity; require downstream fencing or business idempotency, cooperative cancellation cannot stop arbitrary side effects. No runtime mitigation implemented. CC06 interim report, final sign-off pending remaining experiments.

## Closeout Final candidate
At 2617348 seven regular checks passed; integration 49539046840 confirms external fence PASS, paused worker SKIP. No provider fault run was returned for that head. Inspection found malformed YAML with duplicate latency job and broken test command; repaired in 3162fcf. Reuse previously signed DC04, remove latency replay from this workflow.
CF01 private scheduler clock Now/Wait, real default, startup and loop only; lease/heartbeat clocks unchanged. CF02 actual scheduleLoop with controlled clock and fake dedup store, rollback and misfire; no real Store or reconcile coverage in this test (previous Store replay evidence separate).
CF03–05 actual DurableManager with MySQL Store and Redis Locker, independently advance one provider by 180s, verify skew, await cancellation, deliberately block handler after cancellation, recover abandoned claim and check Lost history. This demonstrates cooperative cancellation boundary, not arbitrary external side effects or simultaneous new handler execution. New tests pending CI. CC02 remains pending dedicated workflow.
CF06 final candidate report, not final PASS. No large performance replay, no merge. Joint gate remains NO-GO until exact-head CI, outstanding scope review and CLR-3.

## CLR-2 closeout sign-off — 2026-12-15
Verified candidate fb49cbdfdde0e47a8167f478200df2e3468ce7fa: seven regular workflows and provider fault workflow 49549158140 succeeded; four large performance workflows skipped. Fault logs: paused worker 3.29s, external fence 0.04s, dual manager 5.20s (Redis 4.12s, MySQL 1.08s), provider clock 0.05s. Both manager cases observed cancellation, released handler, shut down manager, asserted Running before recovery and Lost afterward. Prior Redis timeout at line 112 was consistent with continued claim renewal while handler remained blocked; test now releases handler and waits for shutdown before recovery. No production lease policy change. Indefinitely noncooperative handlers may delay claim recovery; external side effects require downstream fencing/idempotency. Scheduler controlled-clock loop uses fake store; Go workflow 49549150661 passed, individual verbose test evidence unavailable in inspected logs; real store slot replay evidence separate, reconcile rollback not covered. CC01–06 / CF01–06 implemented and bounded closeout accepted with these limitations, not universal clock safety or production SLA. DC04 prior bounded sign-off unchanged. CLR-3 invariant audit and residual risk review remain required; joint merge and release NO-GO. No large performance replay or merge.
