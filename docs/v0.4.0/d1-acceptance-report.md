# D1 acceptance closeout — 2026-12-15

Run 49526465545, workflow head 670f6856568545cfe8bb6cc2c680851ea5c0e3f4. Demo 2b7577119a8349b3d395f4e57facb607726ed331, baseline v0.3.0, candidate a4fb91f7a115d67d75a2e3d714bc067066c34937. All 18 rounds passed. Downloaded ZIPs 16872137706, 16871936390, 16873070021; CRC checks passed. All 18 correctness.tsv files contain 10000/10000/10000. No repeated full experiment.

## Performance
Three-run medians, baseline/candidate:
| Jobs | Producer TPS | Consumer TPS | Producer P99 ms | Attempt P99 ms | Consumer lock waits |
|---|---|---|---|---|---|
|1|389.18/1414.29|252.08/369.04|70.934/23.368|27.740/18.784|29756/13|
|10|1471.74/1901.95|389.47/520.72|41.079/18.168|7.702/12.927|10043/10|
|100|1706.60/1741.18|337.75/472.63|43.814/26.735|14.797/26.978|10011/14|

All eight proposed numeric targets met in every candidate round. Multi-job attempt P99 rises 67.84% and 82.32%, respectively; throughput rises, no specified multi-job P99 target. Causal attribution requires targeted profiling; no new production optimization warranted solely from these samples.

## Resource audit
Docker stats sample medians (CPU percent of one logical CPU), runtime per-process observed maxima:
| Jobs | MySQL CPU B/C | App CPU B/C | RSS MiB B/C | Heap alloc MiB B/C | Goroutines B/C |
|---|---|---|---|---|---|
|1|180.07/249.87|45.88/56.04|14.55/14.17|3.28/2.95|28/27|
|10|236.14/265.53|39.53/47.25|14.21/14.20|2.97/3.19|26/27|
|100|174.78/239.92|37.18/44.20|14.57/14.35|3.18/3.07|26/28|

184 valid runtime samples, 36 stopped-container sampling errors. App CPU pooled across app containers; sampling includes startup/idle, unequal duration. Four logical CPUs, host memory 16759431168 bytes in inspected resources file. Max sampled GC count 90/89; not a rate. Max sampled open connections 6/6, configured 20, sampled wait count/duration zero. No continuous CPU-seconds or leak guarantee. No independent heartbeat/writer latency distribution in verified evidence. Observer cumulative poll time is not writer latency. Producer enqueue latency is not a substitute for all writer operations.

## Decision
DC01 complete; DC02 observed resource summary complete with sampling limitations; DC03 assessed; DC04 open (requires targeted instrumentation and short matched runs, not full D1 replay); DC05 report submitted; DC06 sign-off update. D1 numeric and correctness gates PASS, resource evidence partial. Joint merge and release NO-GO under agreed gate until outstanding clock/lease, fault/invariant review, resource latency evidence and owner branch protection review. No merge authorized.

## CLR-2 verified evidence / DC04 sign-off
Head 11b2bc1, provider workflow 49535399717 and integration 49535400339 passed; seven regular checks passed. Six provider offset checks (0/0,-120/0,-120/-120,-120/180,180/180,-120/-120), ten expired claim races, scheduled slot replay passed. Matched A D D A 1600 tasks, 7200 operation samples, no operation errors. Median of two per-run P99 ms B/D: heartbeat 43.732/20.761, claim 44.431/21.522, complete 15.137/11.507, renew 9.048/10.348, enqueue 7.719/9.171, empty recovery 1.122/1.782. DC04 PASS for bounded diagnostic scope; not production SLA, only two repetitions, prefill enqueue, overlap not measured, TTL 60s. No full D1 replay. Joint merge and release remain NO-GO.
