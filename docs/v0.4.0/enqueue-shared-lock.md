# PR44 Enqueue admission lock

Baseline 2c0057b. READ COMMITTED retained. Enqueue takes job S lock rather than X; UpdateJob/CreateJob writers retain X. Existing dedup lookup precedes enabled/version validation. Insert uses no-op ON DUPLICATE KEY UPDATE id=id, then reads namespace/dedup and verifies sameRequest. Missing dedup after insert means global primary-key collision, returned as ErrConflict. No INSERT IGNORE, no RowsAffected dependency, no overwriting trigger fields. Existing dedup wins as before even when caller ID differs. Assumes SDK-owned schema without custom update triggers. No migration.

Enqueue now uses existing bounded retryTransaction with output reset per callback. Only configured classifier recognizing server-confirmed 1213 rollback may replay; default constructor does not retry; no Begin/Commit/transport retry. Job->trigger versus Claim trigger->job remains a potential deadlock, particularly duplicate upsert; no guarantee of elimination. Claim, Complete, lease and recovery unchanged. Existing scheduled dedup integration plus new distinct admission, collision, disabled replay and shared reader/writer barrier tests. Writer barrier timing test is not exhaustive scheduling proof.

Performance: reuse isolated A/B/C runner with BASE_REF=2c0057b9826cd8bc1d80197501b117af4fe5e59a. A/B disabled compare producer TPS/P99; C diagnostic only. CI smoke is correctness, not D1 target. Phase-specific lock counters added to runner. D1 target 200 TPS intermediate, 300 final; separate process Demo workload needed to compare historical 84.85 TPS. No new performance claims until measured.

## Phase 2 review and measured CI evidence

[Run 49467638083](https://github.com/alandtsang/cronkit/actions/runs/49467638083), [artifact 16845492584](https://github.com/alandtsang/cronkit/actions/runs/49467638083/artifacts/16845492584), measured e214d7d. All eight workflows succeeded at that head. 300 tasks per mode per round, 20 producers, pool 20, two managers/eight workers, isolated schemas, order ABC/CBA. All 1800 completed and succeeded, zero duplicate execution records, zero detected negative durations.

| Round | Mode | Producer TPS | Producer P99 ms | Consumer TPS | Observed consumer TPS | Attempt P99 ms | Producer waits | Producer wait ms | Consumer waits | Consumer wait ms |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | A | 427.22 | 90.201597 | 252.53 | 237.16 | 25.185 | 299 | 12290 | 900 | 5777 |
| 1 | B | 1457.92 | 21.970171 | 249.03 | 236.83 | 30.550 | 0 | 0 | 900 | 5834 |
| 1 | C | 1420.63 | 22.408306 | 254.09 | 237.37 | 27.865 | 0 | 0 | 901 | 5690 |
| 2 | C | 1461.25 | 20.652282 | 256.61 | 236.93 | 27.839 | 0 | 0 | 900 | 5671 |
| 2 | B | 1529.14 | 21.076881 | 259.65 | 237.58 | 24.166 | 0 | 0 | 901 | 5602 |
| 2 | A | 460.02 | 45.132286 | 256.05 | 237.18 | 25.783 | 299 | 11706 | 901 | 5691 |

Medians A/B/C producer TPS 443.62/1493.53/1440.94; producer P99 67.667/21.524/21.530 ms; consumer TPS 254.29/254.34/255.35; attempt P99 25.484/27.358/27.852 ms. B/A throughput 3.367x, producer P99 down 68.19%, attempt P99 up 7.35%. C/B producer TPS down 3.52%; C received 3043 events per round, zero drops. Producer rows read delta 600 each run. Consumer waits remain about three per task; global counters do not identify individual SQL. These are two short CI rounds, not D1 or release gate evidence. Preserve RC performance and clock/lease gates.

### Safety review and test scope

Existing dedup lookup precedes enabled/version and global ID checks. If both unique constraints already conflict with different rows, matching dedup wins; incompatible dedup fails. Concurrent upsert can choose either unique index; final scoped dedup lookup must match, otherwise rollback. No business fields overwritten; custom UPDATE triggers are outside supported schema. New tests cover concurrent manual dedup, cross-job and cross-namespace ID collision, existing dual conflict, concurrent pause/version update and post-update rejection. Existing shared reader/writer barrier retained. The race test allows either legal ordering; it does not force every interleaving. In particular the dual-conflict test covers existing rows, not a forced race between initial lookup and insert.

Enqueue-specific fake driver injects confirmed-deadlock-shaped error at INSERT and commit errors, verifies attempt/write counts and successful retry with configured classifier, no retry by default or after commit failure even if classified. This is deterministic driver-level fault injection, not a real MySQL deadlock or network partition experiment. Commit outcome remains unknown to caller; retry with same dedup key is the recovery mechanism. Existing transaction tests cover rollback failure and exhausted retries. No runtime changes in Phase 2. New tests run through existing Go and distributed integration workflows; results pending. No automatic merge. No large local test required.

## Phase 2 CI confirmation and final targeted regression

Head 7b1a0ea: all eight workflows passed. [Integration](https://github.com/alandtsang/cronkit/actions/runs/49468656914), [performance](https://github.com/alandtsang/cronkit/actions/runs/49468656935). Five Enqueue integration tests passed under race detector. Second 1800-task run: all successful, zero duplicates, zero detected clock anomalies. A/B/C medians producer TPS 392.540/1313.110/1346.870; producer P99 ms 82.005/24.888/22.480; consumer TPS 228.895/228.130/225.235; attempt P99 ms 28.251/28.576/27.752. Producer waits A 299 each round, B/C zero; A wait ms 13247/13754. Consumer waits 900–902 per run. C 6086 events, zero drops. Two CI experiments total 3600 successful tasks; B/A producer 3.37x and 3.35x. Not formal D1 acceptance.

Final targeted driver regression forces initial dedup miss followed by post-upsert matching winner, incompatible winner or missing scoped row (primary-only collision); verifies returned winner and commit/rollback counts. This exercises the previously uncovered resolution branch deterministically, but does not force a real MySQL dual-index race. Real database integration covers concurrent dedup and existing dual conflicts. Actual network commit ambiguity and server deadlock injection remain limitations; release fault testing retained. No runtime changes. Conditional merge recommended after latest CI and owner approval, with formal D1 and original observability gates retained for RC.
