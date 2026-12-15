# Phase 3: overhead attribution

User smoke at e98b700, 1000 tasks per mode, all completed/success, zero duplicates and clock anomalies.

| Mode | Producer TPS | Consumer TPS | Observed TPS | Producer P99 ms | Attempt P99 ms |
|---|---:|---:|---:|---:|---:|
| A | 80.43 | 41.32 | 41.18 | 578.213333 | 235.285 |
| B | 69.97 | 30.17 | 29.99 | 538.014375 | 537.87 |
| C | 55.47 | 30.95 | 30.67 | 817.015292 | 657.89 |

Single sequential run, shared growing database; no causal attribution or gate pass. B/A producer -13%, consumer -27%. Review of baseline-to-candidate runtime diff: SQL, isolation, claim and completion order unchanged. Disabled path skips telemetry time reads and channel sends but adds branches, named returns/defer frame and transaction result assignments. Compiler/escape effects remain unmeasured. No speculative runtime optimization.

New harness creates a fresh randomly named schema for each run (requires CREATE DATABASE; use dedicated local test server/root DSN). No existing schema is deleted. Schemas retained for diagnosis. Warm-up opens/pings 20 connections, not workload warm-up. Global MySQL counters include unrelated activity; use exclusive server. Runtime and pool snapshots, event received/drop totals and median/range report are diagnostic. Fresh schema does not reset server cache or host load. Python 3 required. Compare >=3 matched valid rounds, inspect drops and environment; no automatic gate. CI 20 tasks per mode is correctness smoke, not performance acceptance.
