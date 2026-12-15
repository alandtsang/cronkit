# PR43 final review — 2026-12-15

User experiment on Phase 3 harness: fresh schemas, 20 producers, shared pool 20, two managers with four workers each, 1000 tasks per mode, order ABC/CBA/ABC. All nine runs valid, 9000 completed/success, no duplicate execution records or detected negative durations. CI passed per user report. No claim of exactly-once external effects.

| Round | Mode | Producer TPS | Consumer TPS | Observed TPS | Producer P99 ms | Attempt P99 ms | Events |
|---|---|---:|---:|---:|---:|---:|---:|
|1|A|55.27|39.86|39.70|715.077|272.644|0|
|1|B|67.55|41.23|41.01|549.045|242.947|0|
|1|C|58.19|38.07|37.67|664.193|343.947|10087|
|2|C|70.97|42.90|42.46|614.417|210.173|10081|
|2|B|73.04|31.57|31.24|441.911|538.003|0|
|2|A|45.51|33.77|33.55|1151.119|399.615|0|
|3|A|54.83|38.53|38.07|750.908|266.469|0|
|3|B|64.19|36.94|36.61|445.683|342.724|0|
|3|C|64.09|39.58|39.32|537.430|268.410|10087|

All drops zero; C total 30255. Median B/A changes: producer TPS +23.20%, consumer TPS -4.13%, observed TPS -3.84%, producer P99 -40.65%, attempt P99 +25.70%. C/A: +16.89%, +2.73%, +3.28%, -18.18%, -1.55% respectively. B consumer and attempt P99 fail original 3% gate; C passes 5% observed gate. No waiver implied. Single server, three samples, B always middle, global counters and uncontrolled host/cache effects limit attribution. Earlier 3000-task regression not reproduced consistently. No proof observer improves performance.

| Round | Mode | Row waits delta | Lock time ms delta | Rows read delta |
|---|---|---:|---:|---:|
|1|A|4001|457263|58586|
|1|B|4000|392127|58952|
|1|C|3998|445551|66239|
|2|A|3998|554827|64618|
|2|B|3999|410757|73777|
|2|C|3997|373745|62165|
|3|A|3997|463098|63765|
|3|B|3998|421175|68265|
|3|C|3998|411485|64112|

Pool waits and physical buffer reads zero during all measurement windows. GC A 20, B 20–21, C 21–22. Initial goroutines A/B 23, C 24; end A 39, B 39–40, C 40. C initial heap ~663 KiB vs B ~498 KiB. Snapshots not leak proof. Lock waits cumulative across concurrent transactions, not elapsed time; cannot attribute to individual SQL.

## Safety review and follow-up
No SQL, isolation, token, lease renewal, completion or recovery changes in instrumentation diff. Handler wrapper propagates panic/Goexit to existing executor cleanup. Bounded sink does not block on consumer. Phase2 introduced extra classifier invocation on non-replayable rollback: removed in final review, regression test ensures classifier is not called. Existing retry classifier contract remains trusted. Non-replayable rollback now reported as rollback, not deadlock. Transaction panic classification and public operation panic classification remain telemetry accuracy limitations; no new recovery semantics. Clock reliability fault tests remain release backlog. No new E2E measurements after this correction.

CI microbenchmarks compare actual invalid GetJob and fake-driver transaction against baseline; handler branch benchmark is a proxy, not full executor. Escape diagnostics are compiler output, not proof of runtime allocations. No hard microbenchmark gate on shared runners. Review artifacts before deciding merge. Release candidate must rerun matched E2E performance and retain original gates unless explicitly waived. No further mandatory large local run for this PR.
