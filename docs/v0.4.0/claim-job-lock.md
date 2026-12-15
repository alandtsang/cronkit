# PR46 Claim job shared lock

Stacked on PR45 36d8a131825e89187bbd98bec2d75a98baed98ec. Only change Claim job read X to S. Instance -> trigger -> job order retained. Job writer X lock still serializes config update with claim commit; stale/disabled pending trigger cancellation and executor pre-handler revalidation unchanged. Trigger X lock and atomic execution insert retained. Claim no retry; lease and recovery unchanged. Enqueue job S -> trigger vs Claim trigger -> job can still deadlock; no new retry policy.

Factorial A=PR44 X/X, B=PR45 S/X, C=job-only X/S (temporary worktree patch), D=combined S/S. Observer disabled in all modes. Four balanced Williams orders, 1000 tasks each, 16000 timed tasks, separate 4000 diagnostic tasks with 20ms sampling of Performance Schema wait edges grouped by table and lock modes. Samples are repeated observations, not unique waits or elapsed lock time. No sampling in timed runs. Raw logs and source variants archived. Fresh schemas, same pool20 and two managers x four workers. Global status deltas and exact execution checks retained. CI results pending, no formal D1 equivalence.

Decision: compare C/A, B/A, D/A, D/C and D/B; do not assume both optimizations beneficial. Keep PR45 unmerged. Config and claim-first barrier tests in this PR; real server deadlock/network ambiguity and formal RC gates retained.
