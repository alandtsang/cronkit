# v0.4.0 — Performance & Production Hardening

Status: proposed design; no runtime changes in this PR. Baseline: SDK v0.3.0 (ad472c01bb24c683e66b297764620cafc1bce662), Demo v0.1.0. See [baseline](performance-baseline.md), [lock analysis](mysql-lock-analysis.md), [invariants](transaction-invariants.md), [observability](observability-design.md), [methodology](benchmark-methodology.md) and [acceptance](acceptance-plan.md).

Preserve Go 1.19, MySQL 8.0.16+, existing public contracts, durable queue, Redis/MySQL lockers and management API. No durability relaxation. No exactly-once business side-effect promise.

| Proposed PR | Scope | Exit evidence |
|---|---|---|
| 42 | Design and baseline | Reviewed documents |
| 43 | Operation instrumentation | Correctness, overhead comparison |
| 44 | Enqueue shared job lock | Dedup races and matched producer benchmark |
| 45 | Claim shared instance lock | Draining/heartbeat races and worker scaling |
| 46 | Claim shared job lock | Config races and mixed workload |
| 47 | SQL round trips | Measured reduction without clock/lease regression |
| 48 | Claim scan diagnosis | Actual statement evidence; index only if justified |
| 49 | Optional adaptive polling | Latency/idle cost/Forbid comparison |
| 50 | Concurrency and fault regression | All invariants and providers pass |
| 51 | Candidate integration and release preparation | Matched Demo report, compatibility and release gate |

Numbers are provisional. Merge independently after targeted tests; do not bundle lock changes. P0: instrumentation and three lock changes. P1: SQL, scan and polling work conditional on evidence. P2: batch enqueue feasibility and retention design only; defer public batch API, batch claim, automatic history deletion, new providers and UI redesign. Retention must distinguish history lifetime from dedup lifetime.

SDK candidate must pass Demo before SDK release; Demo v0.2.0 then pins released SDK. No mandatory hour-long local test per PR.

## Clock Reliability & Lease Safety backlog

See [clock reliability](clock-reliability.md). P0 investigation and fault tests before release; runtime changes require separate design and review. Do not silently clamp timestamps or weaken lease checks.

## PR43 acceptance follow-up

[Final report](observability-final.md) records two unmet disabled-path gates. Merge requires explicit review of residual risk; no automatic waiver. Recheck matched performance at PR51 candidate integration. Prioritize PR44–46 lock work after PR43 decision.
