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
