# PR46 Claim job shared lock

Stacked on PR45 36d8a131825e89187bbd98bec2d75a98baed98ec. Only change Claim job read X to S. Instance -> trigger -> job order retained. Job writer X lock still serializes config update with claim commit; stale/disabled pending trigger cancellation and executor pre-handler revalidation unchanged. Trigger X lock and atomic execution insert retained. Claim no retry; lease and recovery unchanged. Enqueue job S -> trigger vs Claim trigger -> job can still deadlock; no new retry policy.

Factorial A=PR44 X/X, B=PR45 S/X, C=job-only X/S (temporary worktree patch), D=combined S/S. Observer disabled in all modes. Four balanced Williams orders, 1000 tasks each, 16000 timed tasks, separate 4000 diagnostic tasks with 20ms sampling of Performance Schema wait edges grouped by table and lock modes. Samples are repeated observations, not unique waits or elapsed lock time. No sampling in timed runs. Raw logs and source variants archived. Fresh schemas, same pool20 and two managers x four workers. Global status deltas and exact execution checks retained. CI results pending, no formal D1 equivalence.

Decision: compare C/A, B/A, D/A, D/C and D/B; do not assume both optimizations beneficial. Keep PR45 unmerged. Config and claim-first barrier tests in this PR; real server deadlock/network ambiguity and formal RC gates retained.


## Final acceptance evidence (2026-12-15)

Verified head 8379e233271a6428219d17c8ae3ee08938184b07: all ten workflows passed. PR45 and PR46 remain unmerged.

| Experiment | Tasks | Evidence |
| --- | ---: | --- |
| Factorial, 10k per run | 200000 | https://github.com/alandtsang/cronkit/actions/runs/49475708482 |
| Worker scaling | 280000 | https://github.com/alandtsang/cronkit/actions/runs/49479113336 |
| Pool scaling and separate plan diagnostics | 510000 | https://github.com/alandtsang/cronkit/actions/runs/49484704287 |

All 990000 tasks in these selected runs succeeded, with no duplicate execution records or detected clock anomalies. This is workload-specific evidence, not an exactly-once guarantee for external handler side effects.

Factorial median consumer TPS A/B/C/D: 225.660/226.085/287.565/356.810. Combined versus baseline: +58.12% TPS, attempt P99 30.922 to 18.146 ms, row waits 30003.5 to 10.5. Global counters are not per-query attribution.

Pool experiment: 4 repeats per configuration, shared sql.DB across managers, 20 producers, no-op handler. Median consumer TPS:

| Managers x workers | 20 | 32 | 48 | 64 |
| --- | ---: | ---: | ---: | ---: |
| 2 x 8 | 699.52 | 711.98 | 748.61 | 749.16 |
| 4 x 8 | 709.02 | 717.62 | 751.11 | 715.23 |
| 8 x 4 | 726.21 | 752.89 | 727.63 | 750.97 |

Pool 20 had zero consumer pool waits at 16 workers; pool 48 was the smallest tested capacity with zero waits at 32 workers. Pool 64 offered no consistent extra benefit. These are starting points for load testing, not production defaults. Size per shared pool, account for other DB users and aggregate connections across processes; monitor DBStats WaitCount/WaitDuration deltas, throughput, tail latency and server resources. Do not override caller-owned pool settings.

Representative EXPLAIN (2 x 8): ix_claim, ref, namespace/state, no filesort, estimated 4994 examined, 6 produced. Estimates are not actual scans; LIMIT 1 can terminate early. No CPU evidence or actual per-statement scan attribution yet. Query/index changes belong in a separate PR.

### Release checklist

- F01: complete all job read/write paths and lock order audit (open).
- F02: actual Claim-first job writer barrier (open; raw shared-lock proxy passed).
- F03: job mutation API concurrency (partial; raw SQL writer-first tests passed).
- F04: Allow/Skip/Delay targeted regression (open).
- F05: real InnoDB deadlock test submitted; CI evidence required.
- F06: commit ambiguity and atomicity (open; distinguish injected driver error from actual network ambiguity).
- F07: heartbeat/draining/recovery targeted regression (partial).
- F08: pool tuning guidance above (submitted).
- F09: performance evidence summary above (submitted; final safety evidence pending).
- F10: joint review and formal release gates (open).

Do not merge either PR until P0 gates and formal RC gates are reviewed. Merge PR45 first, retarget PR46 to main, inspect resulting diff and rerun CI before manual merge. No automatic retry or production behavior change in final acceptance.


### FA-2 and FA-3 review

FA-2 head 0a48002: seven automatic workflows passed. Integration run https://github.com/alandtsang/cronkit/actions/runs/49497727110 confirms real Claim commit barrier with UpdateJob and disable, pre-commit rollback and post-commit injected error. The real deadlock victim was writer; claim victim remains unverified on the server.

Source review of MySQL transaction paths:
- Claim: instance S -> trigger X -> job S -> execution insert.
- Enqueue: job S -> trigger insert/duplicate-key write; reverse order relative to Claim and retry completion remains a possible deadlock. Only replay-safe callbacks use the existing bounded classifier-based retry; never retry commit errors.
- CreateJob and UpdateJob: job X (insert/duplicate or locking read); GetJob/ListJobs are nonlocking reads.
- Complete: trigger X -> optional job X for retry admission -> execution X.
- RenewClaim and CancelPending: trigger X; RecoverExpired: trigger X (SKIP LOCKED) -> execution X.
- RegisterInstance and Heartbeat: instance X; Draining cannot return to Online.
- Durable executor rechecks job configuration before handler entry; this is not a guarantee that a later mutation cancels an already admitted handler.
- Durable Allow permits concurrent handlers; Forbid uses a separate job lease and skips contention. Durable Queue is explicitly unsupported at registration; a persisted Queue policy fails execution rather than silently allowing concurrency.

FA-3 tests submitted: Allow/Forbid handler overlap, Queue registration rejection, pause/resume via versioned UpdateJob, concurrent recovery workers, stale completion rejection, draining no-resurrection and pending work preservation. CI pending. Pause/resume test is sequential; prior FA-2 disable barrier supplies concurrent mutation evidence. Recovery test covers concurrent recoverers, not a synchronized Claim/Recovery race. Claim victim deterministic server test remains open. Review of these source paths is not a full repository-wide joint review. No merge authorized; retain final performance replay and release gates.


### FA-3 closeout and joint review

FA-3 head 91dec33 passed all seven automatic workflows; integration 49498442893 passed Allow, Forbid, Queue rejection, Recovery/Draining and Pause/Resume. Writer was again the deadlock victim.

Closeout adds a weighted writer (32 independent targeted trigger updates by primary key) and requires actual Claim victim error 1213, rollback and explicit reclaim. InnoDB victim selection is heuristic, not contractual. Adds real Claim precommit barrier with concurrent RecoverExpired, then forced expiry and recovery; changes policy test to two managers with one worker each, shared database and locker. These are same-process distinct instance identities, not separate process fault tests. CI pending.

Joint review: PR45 base c6d33f9, head 36d8a13; PR46 base 36d8a13, closeout test head 393caee. Both open and mergeable at inspection. Changed-file inventory confirms only production file is store/mysql/claims.go, with two locking read clauses changed across stack. No schema, token, retry or public API changes. Existing reverse lock order and ambiguous commit caveats remain. Prior 990000-task evidence is historical, not a final-head replay. PR45 alone showed no established throughput gain; combined variant is the intended performance candidate.

Release checklist (all mandatory before final approval):
- [ ] Seven automatic workflows green at final head, inspect closeout test logs including actual claim victim.
- [ ] Confirm full performance workflow invocation is possible before merge: workflow_dispatch-only new workflows may not be available until present on default branch. Use explicit gated PR trigger or authorized equivalent if needed; do not waive replay.
- [ ] Replay matrix, topology and pool experiments on final candidate; archive refs, logs and correctness checks; retain formal D1/clock/lease RC gates.
- [ ] Verify branch protection and exact PR45 head CI, obtain owner approval of joint findings.
- [ ] Manually merge PR45 first only after joint approval, retarget PR46 to main, inspect diff and rerun required checks; manually merge PR46 only after approval.
- [ ] No automatic merge, no PR47 in this scope.

Review scope: production lock changes and changed-file inventory reviewed, not a line-by-line independent review of every benchmark/test/workflow. Remaining review and release checks are open.


### Release Gate launch

Closeout 552239b: 7/7 automatic workflows passed; integration 49500070032 observed both writer and claim deadlock victims, weighted test 0.18s, two-manager Allow/Forbid 0.09/0.08s, Claim/Recovery barrier 0.02s. PR45 exact head 36d8a13 independently verified 7/7 successful workflows (integration 49471752262). Both PRs remain open.

Three full performance workflows now support explicit pull_request labeled event release-perf, restricted to same-repository head, with checkout pinned to event head SHA. Ordinary synchronize events do not launch these workloads. Manual dispatch remains available where GitHub permits. Run all three on the same candidate and verify artifact provenance before acceptance.

Release review: weighted deadlock victim selection is heuristic and can cause CI failure on different server versions; lock wait observation is table-level, not exact session attribution. Commit fault wrapper is semantic injection, not network failure. Performance comparisons use shared sql.DB, synthetic handlers and fresh schemas; do not infer production capacity or exactly-once effects. No performance thresholds are waived. Final D1, clock and lease gate evidence must be checked against original release requirements, not substituted with smoke results.

Rollback plan: before merge leave both PRs open; after combined merge, revert PR46 first, then PR45 if needed, using reviewed revert PRs and CI. No schema migration is required by these two SQL changes. Quiesce affected workers if correctness incident requires it; reconcile claimed/lost executions before any manual replay. Never replay ambiguous side effects automatically. Owner approval required for each merge or revert.
