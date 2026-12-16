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

## Closeout candidate — TI02–TI08
Prior exact-head fa83b7b regular CI 7/7 passed. New evidence pending:
- TI02 C02 TestInvariantClaimInsertRollback (real transaction, driver-injected execution INSERT error, pending/attempt zero/no history, explicit reclaim); C04 TestInvariantPauseDedupPrecedence and TestInvariantPauseBeforeHandler (real MySQL locker behind acquisition barrier). Pause is not atomic with already admitted handlers.
- TI03 C07 TestInvariantMySQLLockerUnavailable closes independent locker pool while Store stays live, verifies failed execution and no handler entry. Not a server outage.
- TI04 C08 TestInvariantRetryBackoff checks DB timestamp lower bound, early NoWork and subsequent distinct token/attempt; explicit Store delay, not full SDK jitter policy. C10 TestInvariantCompleteCommitBoundary checks rollback and committed response loss, one commit callback, no blind replay, stale token rejection. Driver simulation not actual network partition.
- TI05 C12 compared v0.3.0 and candidate: store/store.go, locker/locker.go and go.mod byte-identical; DurableOptions byte-identical, existing public durable methods retained, NewDurableObserved additive. Custom locker barrier exercises interface delegation; not proof for every third-party provider. Go 1.19 and stable CI required.
- TI06 R02 TestSchedulerMySQLReconcileRollback runs actual private scheduler loop against real MySQL, controlled clock, verifies distinct persisted slots and at least three reconciliation reads. Tagged test, temporary module file in existing integration workflow, no SDK dependency change. Does not simulate host clock changes or schedule configuration changes during rollback.
- TI07 R01 propose defer cancellation grace redesign only with explicit owner acceptance; monitor long-running cancelled handlers, alert on lease loss, require bounded cooperative handlers; no runtime policy change. R02 targeted test pending. R03 retain explicit contract: idempotency/downstream fencing, no external exactly-once, no Redis monotonic fence. Owner approval of residual risks outstanding.
- TI08 candidate report updated, final sign-off pending exact-head CI and owner risk acceptance. C01/C03/C05/C06/C09/C11 prior bounded evidence unchanged. C02/C04/C07/C08/C10/C12 pending new tests or audit confirmation. No large replay, no merge. Joint release gate NO-GO.

## Verified Closeout checkpoint
Exact tested head 2cc44cb8cc542691fa9707ccd5efd562971973b5: seven regular workflows passed. Integration https://github.com/alandtsang/cronkit/actions/runs/49697043951 reports PASS: TestInvariantCompleteCommitBoundary (0.07s), TestInvariantClaimInsertRollback (0.03s), TestInvariantBacklogReopen (1.31s), TestInvariantRetryTerminal (0.08s), TestInvariantMySQLLockerUnavailable (0.08s), TestInvariantPauseDedupPrecedence (0.02s), TestInvariantRetryBackoff (2.05s), TestInvariantPauseBeforeHandler (0.07s), TestSchedulerMySQLReconcileRollback (0.03s). C01–C12 now have passing evidence within the explicitly bounded closeout scope; this is not exhaustive fault coverage. R02 targeted scenario passed; concurrent schedule edits during rollback remain outside scope. R01 owner acceptance of deferred cancellation-grace design and R03 external idempotency/fencing contract remain pending. TI08 technical evidence recorded; final owner sign-off and joint release gate remain NO-GO. No merge or large performance replay authorized. This documentation commit itself has not yet been CI verified.
