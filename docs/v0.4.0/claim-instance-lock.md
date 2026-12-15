# PR45 Claim instance shared lock

Baseline c6d33f9e281119cc33dbbd48d459306782f676ca. Change only the instance state SELECT in Claim from FOR UPDATE to FOR SHARE. READ COMMITTED and lock order instance -> trigger -> job retained. Trigger X lock SKIP LOCKED and job X lock unchanged. Instance shared lock held until commit/rollback; Heartbeat and RegisterInstance retain X locks. Draining commit excludes subsequent claims, not already committed executions. Heartbeat cannot resurrect draining instance. Claim checks persisted Online state, not heartbeat age; missing instance returns ErrNotFound. Offline is derived elsewhere; no new expiry policy. Claim uses ordinary transaction, no automatic deadlock or commit retry. Existing recovery and lease semantics unchanged.

Tests: shared reader compatibility, writer exclusion, post-draining rejection, pending preservation, missing instance, resurrection rejection, ten workers and concurrent heartbeat, exact trigger IDs and execution uniqueness. Barrier uses external shared transaction as proxy and bounded timing; not exhaustive proof of all interleavings. Existing transaction tests cover commit ambiguity; Claim-specific fault injection pending. No runtime changes beyond one SQL lock clause.

CI comparison uses PR44 baseline, 300 tasks x 3 modes x 2 rounds, fresh schemas, same pool/workers. Compare A/B consumer TPS, attempt P99, phase-specific global row waits; C observer diagnostic. Producer is control. Remaining job X lock may limit gain; no guaranteed speedup. Formal D1 and clock/lease gates retained. CI and measured results pending.

## Phase 1 measured evidence

All nine workflows passed at e7e0604. Integration run 49470206214: shared barrier 0.14s, concurrent heartbeat 1.03s. Performance run 49470206229, 1800/1800 success, zero duplicate executions, zero detected clock anomalies, all samples valid.

| Round | Mode | Producer TPS | Consumer TPS | Observed TPS | Producer P99 ms | Attempt P99 ms | Consumer waits | Consumer wait ms | Consumer rows read |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
|1|A|1289.48|266.93|237.52|51.960489|32.988|900|5802|4283|
|1|B|1600.65|273.00|237.66|29.480608|37.719|596|5719|4304|
|1|C|1377.59|222.95|198.28|34.542990|84.453|565|7318|4536|
|2|C|1594.10|205.01|198.18|26.768735|49.286|579|7390|4364|
|2|B|1556.34|247.10|237.58|28.770607|60.074|577|6348|4183|
|2|A|1820.30|225.61|197.04|26.641263|55.651|900|7213|4510|

Producer waits zero and rows read 600 in all six runs. C received 3043 events each, zero drops. B/A median consumer TPS +5.60%, waits -34.83%, cumulative wait time -7.28%, attempt P99 +10.33%. C/A consumer TPS -13.11%, attempt P99 +50.88%. No causal attribution to observer or individual SQL from global counters. Remaining job X lock is a hypothesis for contention redistribution. Short runs, two repetitions, B always middle; no performance acceptance or waiver.

## Phase 2

Add writer-first real MySQL barrier: uncommitted draining update blocks Claim, after commit Claim returns no work and leaves pending trigger/no execution. This uses raw SQL writer and bounded timing, not exhaustive interleaving proof. Add Claim-specific deterministic driver faults at execution insert and commit; verify single transaction, no classifier invocation, rollback on insert error, no automatic retry on commit ambiguity. Not a real network fault or server deadlock. Actual claim-first barrier still requires direct lock-wait evidence.

Increase comparison to 1000 tasks per mode, three repetitions (9000 total), same baseline and topology. Repeat CI evidence before deciding merge; retain all formal RC gates. No runtime changes in Phase 2.
