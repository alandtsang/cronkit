# Acceptance and release gates

Per PR: docs review for design; gofmt/vet/unit/race/build for code; real MySQL and Redis integration for transaction/lease changes. Existing workflows remain unchanged in PR42. Targeted tests and benchmark evidence for each performance change, full regression at milestones and release. Do not skip existing coverage. Parallelize independent suites/caching only in separate reviewed change.

| Gate | Required evidence |
|---|---|
| SDK | Unit/race/build, Go 1.19, public API/custom provider compatibility |
| Transactions | All C01–C12 in [invariants](transaction-invariants.md), deterministic concurrency and rollback tests |
| Distributed | MySQL and Redis lockers, multi-instance claim, scheduled dedup, config and draining |
| Faults | DB/Redis outage, worker kill, network isolation, lease loss, backlog/restart and recovery |
| Performance | Matched D1 baseline/candidate >=3 repetitions, targets and regressions reported |
| Resources | Pool waits, goroutines, memory, CPU, heartbeat and writer latency; compact stability/history regression |
| Release | Demo candidate full acceptance, SDK main CI, changelog, migration/rollback instructions, release notes |

Performance targets in [baseline](performance-baseline.md) are proposed. Any miss requires explicit review and documented reason; correctness failure blocks release. No weakened fsync/durability or lease semantics. Forbid success+expected skipped is not all handlers successful. Check exact IDs and attempt counts. Long soak 30–60min or longer optional risk-based, not routine local gate. Prefer short targeted local runs; full CI coverage remains.

PR42 is documentation only: no new executable benchmark or runtime changes; validate relative links and consistency. PR43 implements measurement. PR44–46 each require targeted race tests and before/after data before merge. PR47–49 conditional on evidence. PR50 full regression. PR51 final candidate report. Release SDK only after candidate Demo passes; then pin SDK release in Demo and release Demo v0.2.0. No tag or merge performed by this plan.
