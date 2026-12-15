# Performance baseline

Source: [Demo baseline](https://github.com/alandtsang/cronkit-demo/blob/v0.1.0/docs/performance-baseline.md), [final report](https://github.com/alandtsang/cronkit-demo/blob/v0.1.0/docs/performance-final-report.md), [backlog](https://github.com/alandtsang/cronkit-demo/blob/v0.1.0/docs/sdk-v0.4-backlog.md). Historical single-run observations, not SLA or fresh measurements.

D1: 10000 triggers, producer concurrency 20, pool 20, two instances, four workers each, noop Allow, observer poll 250ms.

| Jobs | Producer TPS | Consumer TPS | Producer P99 ms | Attempt P99 ms | Producer target TPS | Consumer target TPS |
|---|---:|---:|---:|---:|---:|---:|
| 1 | 84.85 | 119.38 | 481.954 | 95.318 | 300 | 300 |
| 10 | 344.47 | 139.17 | 142.329 | 55.707 | 450 | 300 |
| 100 | 384.10 | 137.10 | 136.107 | 52.725 | 500 | 300 |

Single-job P99 targets: producer <=150ms, attempt <=50ms. PR44 intermediate producer target 200 TPS. Targets are hypotheses, not guarantees. Producer row-lock waits 9999/8953/0 across D1; consumer waits 30029/10029/10038. Job distribution supports contention hypothesis; does not isolate all causes. D2 observer poll 250/2000ms: consumer 120.70/116.45 TPS, rows read 16682570/6023880; observer itself contributes reads. Prepared statement digest coverage incomplete; EXPLAIN estimates not actual scans.

Historical environment: Docker Desktop 4.24.2, Engine 24.0.6, ARM64, 12 CPUs, 8232427520 bytes allocated. History growth and single-run variance confound comparisons. Rebaseline on matched environment.

Stability context: one-hour Allow 34471 success; Forbid 35448 accepted, 10975 success and 24473 expected skipped. Queue P99 ~976/985ms. History regression 80266 trigger and execution rows each; five 20-row pages 2.39–3.70ms. These are bounded local observations, not proof of leak freedom or million-row scalability. Forbid skip causality remains unverified.
