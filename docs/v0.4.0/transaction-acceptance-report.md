# CLR-3 transaction acceptance — candidate report

Decision: pending targeted CI and residual risk approval; NO-GO for joint merge or release. Evidence head fb49cbdfdde0e47a8167f478200df2e3468ce7fa. Verified integration log https://github.com/alandtsang/cronkit/actions/runs/49549150595 and isolated fault log https://github.com/alandtsang/cronkit/actions/runs/49549158140. Go 1.19.13 and stable workflow 49549150661 succeeded. Test names below were observed passing in integration logs unless marked pending. New tests in f34018965f8c3e4a6bf6c3f03dc433a62f6081c6 are not yet verified.

| ID | Evidence | Status / limitation |
|---|---|---|
| C01 | TestMySQLQueue, TestEnqueueManualConcurrent, TestEnqueueUniqueConstraints | Same key 100, mismatch and PK collision evidenced; 100 distinct pending TestInvariantBacklogReopen |
| C02 | TestMySQLQueue, TestClaimCommitBoundary, TestClaimJobWeightedDeadlock | Atomic rollback and competing claim evidenced; statement-level insert failure not separately injected |
| C03 | TestConcurrentConfigCAS, TestEnqueueConfigRace, TestClaimFirstJobUpdateCommitBarrier | PASS scoped |
| C04 | TestFinalPauseResumeVersion, TestClaimJobWriterFirst, TestCrossInstanceConfigAcceptance | Partial: exact pre-handler barrier and dedup precedence require source-level audit |
| C05 | TestClaimDrainingWriterFirst, TestClaimFirstDrainingBarrier, TestFinalRecoveryAndDraining | PASS scoped |
| C06 | TestClockClaimBoundaries, TestClockExpiredClaimRace, TestFinalClaimRecoveryBarrier, TestMySQLRecovery | PASS scoped; wrong namespace pending new test |
| C07 | TestMySQLLocker, TestRedisLocker, TestFinalDurableConcurrency, TestRedisClientLossAndLongRenewal, TestDualProviderManager | Partial: MySQL dependency outage at handler entry not independently evidenced |
| C08 | TestRetryHistoryAndConfigCAS, TestRealCompletionDeadlockRetry, TestMySQLRecovery | Partial: retry exhaustion/config change pending TestInvariantRetryTerminal; strict backoff lower bound not separately asserted |
| C09 | TestProcessExitRecovery, TestFinalClaimRecoveryBarrier, TestFinalRecoveryAndDraining, TestClockPausedWorker | PASS scoped |
| C10 | TestClaimCommitBoundary | PASS for claim commit injection, not actual transport outage or all mutation paths |
| C11 | TestProcessExitRecovery, TestEnqueueUniqueConstraints | Pending TestInvariantBacklogReopen: close/reopen pool, 100 pending tasks, cross-namespace renew/complete; not database server restart |
| C12 | Go workflow, TestManagementAcceptance, TestFinalDurableQueueRejected | Partial: custom provider API compatibility review outstanding |

## Residual risks
R01: High availability risk, not established internal state corruption. Job lease loss cancels handler but claim renewer can remain alive until handler returns. Recommend explicit cancellation grace policy design and monitoring; do not silently change lease behavior. Owner approval required before deferring.
R02: Scheduler controlled-clock fake store and real-store dedup replay are separate evidence. Real store reconcile rollback remains unverified. Do not claim end-to-end coverage.
R03: External effects are not exactly-once. Cooperative cancellation and downstream fencing demonstrated in bounded tests; Redis has no monotonic fencing token. Require business idempotency or downstream fencing where supported; document operational contract.

No large performance replay, no production changes, no merge. New tests use ordinary integration workflow. Final sign-off requires exact-head CI and explicit review of remaining gaps, including branch protection and release milestone requirements.

## Targeted CI checkpoint
Verified head 3963bb5699df0abd46003d607c077e7dbd79aede: all seven regular workflows passed. Integration run https://github.com/alandtsang/cronkit/actions/runs/49550840951 explicitly reports TestInvariantBacklogReopen PASS (0.98s) and TestInvariantRetryTerminal PASS (0.06s). Initial retry test failed validation because MaxAttempts > 1 requires nonzero InitialBackoff; corrected fixture only. C01 distinct requests and C06 namespace checks now evidenced; C11 pool reopen/backlog isolation evidenced, not server restart. C08 exhaustion and config change evidenced, strict backoff remains open (test uses explicit zero RetryAfter). Remaining C02/C04/C07/C10/C12 and R01–R03 gaps remain as above. No final sign-off or merge authorization.
