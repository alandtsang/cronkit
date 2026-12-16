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

## Final CI evidence and conditional merge proposal

Measured commit 3111e4980afd6e756ec7ccaa29f7cfea459b39ef. All seven workflow runs for that head succeeded. [Microbenchmark run](https://github.com/alandtsang/cronkit/actions/runs/49463052225), [six-file artifact](https://github.com/alandtsang/cronkit/actions/runs/49463052225/artifacts/16844185429). Go 1.19.13, linux/amd64, Xeon 6973P-C, five samples, 200ms benchtime.

| Benchmark | Median ns/op | Range ns/op | B/op | allocs/op |
|---|---:|---:|---:|---:|
| Baseline Store | 3.434 | 3.432–3.458 | 0 | 0 |
| Candidate disabled Store | 9.260 | 9.209–9.304 | 0 | 0 |
| Baseline transaction | 746.0 | 740.3–840.7 | 336 | 6 |
| Candidate disabled transaction | 749.2 | 745.6–765.8 | 336 | 6 |
| Handler disabled | 2.379 | 2.341–2.473 | 0 | 0 |
| Handler observed | 89.87 | 89.66–90.92 | 0 | 0 |
| Record | 84.92 | 84.71–85.48 | 0 | 0 |
| Parallel Full | 60.85 | 60.56–61.09 | 0 | 0 |
| Parallel Drain | 126.50 | 117.1–137.5 | 0 | 0 |

Store +5.826 ns (169.66% relative on invalid-input path); fake transaction +3.2 ns (+0.43%). Handler observed includes synchronous event read. Parallel Drain median drops/op 0.8077 (range 0.7656–0.8450); attempts are not successful delivery throughput. Historical 9000-task workload had zero drops, not a universal guarantee. Monitor drop counter and size/consume sink appropriately. No new allocation in measured paths.

### Compiler diagnostics (artifact inspected)

Both baseline and candidate transactionOnce cannot inline due to DEFER; transaction remains inlineable (cost 64). Baseline GetJob cannot inline (cost 197 exceeds 80); candidate cannot inline due to DEFER. Therefore loss of GetJob inlining is not an explanation for measured delta. Candidate jobs.go:87:9, store.go:108:9 and durable_executor.go:200:8 report "func literal does not escape" for GetJob, transaction and handler observation closures respectively. Handler wrapper cannot inline due to DEFER. Captured result/error by reference does not by itself imply heap allocation. These diagnostics and microbenchmarks support no new allocations in selected paths, not a whole-SDK allocation or latency guarantee.

### Decision proposal (owner approval pending)

Recommend conditional merge of PR43 into development main, not release acceptance. Historical B consumer TPS -4.13% and attempt P99 +25.70% remain FAIL against 3% gate. C historical results pass observed 5% gate; latest runtime correction has only CI/smoke and microbenchmark evidence, not fresh full E2E. No causal attribution of E2E regressions to observer or database proven. No threshold relaxation. No automatic merge. Owner must explicitly accept residual risk before merging. At PR51 release candidate rerun matched E2E A/B/C against same optimized runtime for observer on/off, retain pre-observability reference for overall regression context, report matched valid rounds, drops and phase-specific lock metrics. Preserve original gates or require explicit documented release decision; clock reliability/lease safety fault tests remain release prerequisites. No further large local run required for PR43 conditional merge. CI warning about deprecated Node20 action runtimes is maintenance follow-up, not failure.



## Final release disposition — 2026-12-16

The owner expressly accepts and defers PR43 historical observability overhead risk for v0.4.0. This closes the residual decision gate described above by explicit risk acceptance, **not by a passing remeasurement**. Retain the original targets (3% disabled / 5% observed) and the recorded B/A threshold misses (consumer TPS −4.13%, observed TPS −3.84%, attempt P99 +25.70%). Historical C/A is a limited measurement, not proof of overhead on the combined optimized runtime. Default operation telemetry is disabled; the enabled path is opt-in, bounded and best effort, with a drop counter. Host/cache/lock contention and instrumentation costs were not isolated by the old E2E setup. Do not claim that telemetry is free or that it caused all differences.

Follow-up (post-v0.4.0, scope/owner schedule to be agreed): compare optimized-runtime matched telemetry variants with balanced order and repeated measurements, include disabled and enabled latency, attempt/consumer TPS, sink drops, allocations and CPU profiles, preserve workload correctness and original thresholds; optimize only demonstrated hot paths without changing lease, transaction or error semantics. Production rollout monitor TPS/P99, pool waits, CPU, sink drop count and errors; disable optional telemetry if it contributes to an unacceptable regression. Keep prior correctness and fault boundaries. No large performance rerun, new runtime optimization, merge, tag or release authorized by this decision. See [joint sign-off](release-sign-off.md).
