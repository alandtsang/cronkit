# CronKit v0.4.0 — Performance & Transaction Reliability

Release metadata finalized: 2026-12-16. Verified combined SDK merge SHA: `a895bfa08342326f08432d2748cae397be9d1951`. Compact real-container Demo acceptance [PASS](https://github.com/alandtsang/cronkit-demo/actions/runs/49707734761), exact module `v0.3.1-0.20261216030946-a895bfa08342`. Publication is tracked by the [v0.4.0 GitHub Release](https://github.com/alandtsang/cronkit/releases/tag/v0.4.0).

## Highlights

- Lower MySQL Enqueue contention with shared job configuration lock and safe dedup upsert, retaining namespace/request matching and config version checks.
- Lower Claim contention with shared locking reads on instance and job configuration, retaining exclusive trigger selection (SKIP LOCKED), atomic claim/attempt insert, stale claim protection and writer exclusion.
- Optional operation telemetry with bounded best-effort sink and drop count; no added telemetry library dependency, disabled by default. See [telemetry usage](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/observability-usage.md).
- Targeted evidence for C01–C12 transaction invariants, worker recovery, dual-provider lease failure, controlled clock skew and rollback, actual MySQL scheduler reconcile; production scheduler clock defaults to real time. No new migration or lease policy.
- Existing management API, embedded web UI and public Store/Locker contracts retained.

## Evidence and qualifications

D1 [acceptance run](https://github.com/alandtsang/cronkit/actions/runs/49526465545) at SDK candidate a4fb91f7a115d67d75a2e3d714bc067066c34937 and Demo 2b7577119a8349b3d395f4e57facb607726ed331 versus v0.3.0, 18 valid rounds (three per variant per job count, 10k tasks each):

| Jobs | Baseline consumer TPS | Candidate consumer TPS | Candidate producer TPS | Baseline/candidate attempt P99 ms |
| --- | ---: | ---: | ---: | ---: |
| 1 | 252.08 | 369.04 | 1414.29 | 27.740 / 18.784 |
| 10 | 389.47 | 520.72 | 1901.95 | 7.702 / 12.927 |
| 100 | 337.75 | 472.63 | 1741.18 | 14.797 / 26.978 |

Three-run medians; historical candidate met all eight numerical D1 targets. The multi-job attempt P99 rose; no specified multi-job threshold. A separate final lock replay (99 runs and 990,000 tasks; same measured SDK candidate) reported median matrix consumer TPS 168.130→328.980, attempt P99 203.317→125.868 ms, lock waits 30,000→14.5. Those figures are a distinct observer-disabled synthetic workload, not the Demo D1 result, and not a production capacity promise. Historical evidence is carried forward with production-diff review, not an exact final-head remeasurement. See [sign-off](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/release-sign-off.md), [D1](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/d1-acceptance-report.md), [transaction acceptance](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/transaction-acceptance-report.md) and [clock/lease acceptance](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/clock-lease-acceptance.md).

## Compatibility / upgrade

- Go 1.19.13 and stable CI; use a maintained Go release in production. MySQL 8.0.16+ remains declared minimum; representative CI MySQL 8.0.46 / Redis 7.4.12. Not a MariaDB/older-server or every custom provider certification.
- Store/Locker public contracts, `DurableOptions`, root and integration module files, migration runner and all six migration SQL files are unchanged from v0.3.0. Optional observation constructors are additive. Run Migrate as before, verify the existing migration ledger; no v0.4.0-specific DDL/downgrade migration. Enqueue upsert assumes SDK-owned schema without custom UPDATE triggers.
- Follow the [staged upgrade and rollback plan](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/release-sign-off.md). Preserve namespace, job/request identity, existing rows and provider lock prefixes; fresh instance IDs; quiesce/drain and test on populated staging data first. Roll back the pinned application/library version with retained schema/data if needed, after reconciling uncertain executions. Mixed-version live upgrade/rollback is not independently certified.
- Install the tagged module with `go get github.com/alandtsang/cronkit@v0.4.0` once the tag exists. Previous stable version: v0.3.0.

## Known limits / accepted risks

- Context cancellation is cooperative; a handler ignoring cancellation can delay claim recovery and continue side effects. Cancellation-grace policy deferred. Require bounded handlers, monitor lease loss/stuck workers.
- Clock tests cover bounded provider-process offsets and an actual scheduler loop with controlled clock; not arbitrary wall-clock failures, production NTP or concurrent schedule edits during rollback. Keep provider/host clocks consistent and alert on skew/jumps.
- No exactly-once external effect guarantee. Use stable request IDs for enqueue retry, business idempotency and downstream fencing where supported. Redis lockers do not expose monotonic fencing. Unknown commit or lost outcomes must be reconciled; never blindly replay.
- PR43 historical disabled-path overhead exceeded its target (consumer TPS −4.13%, attempt P99 +25.70% versus 3% target). Owner accepted/deferred this risk for v0.4.0 without reclassifying it as PASS; optional telemetry disabled by default, monitor drops and performance, matched isolated optimized-runtime test/tuning deferred. [Evidence](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/observability-final.md).
- Claim/Enqueue lock ordering still permits deadlocks. Only explicitly replay-safe rollback paths with correct configured classifier can retry; commit uncertainty is not known rollback. No promise of unlimited throughput or zero duplicates of business effects. No arbitrary outage/failover certification.

Final pre-publication gate: both explicitly approved stacked merges, exact combined main CI (7/7) and final compact Demo smoke/functional verification with exact SDK pin completed. Release notes reviewed; technical GO within documented boundaries. The owner explicitly authorized the v0.4.0 publication on 2026-12-16, conditional on exact final main CI and tag target verification. No new large performance experiment or Demo v0.2.0 publication. [Preparation checklist](https://github.com/alandtsang/cronkit/blob/v0.4.0/docs/v0.4.0/release-preparation.md).
