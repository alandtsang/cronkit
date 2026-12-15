# A/B/C SDK overhead harness

Run from a clean candidate checkout against a disposable MySQL 8 database with parseTime=true&loc=UTC. The script creates detached worktrees and copies an identical test harness into each integration module. A = PR42, B = candidate existing constructors, C = candidate observed constructors with a draining consumer. Two managers in one process, shared pool20, workers4 each, 20 producers, isolated enqueue then consume, noop Allow, 250ms observer polling. This is a focused SDK comparison, not the separate-process Demo D1 benchmark. No Redis dependency for this Allow workload.

```bash
export CRONKIT_MYSQL_DSN='user:password@tcp(127.0.0.1:3306)/disposable?parseTime=true&loc=UTC'
AB_N=1000 AB_REPEAT=1 bash scripts/observability-ab.sh
AB_N=10000 AB_REPEAT=3 bash scripts/observability-ab.sh
```

Each run uses a new namespace; historical rows accumulate. For rigorous comparison restore identical database snapshots between runs or use separate equivalent databases; this script does not reset or delete database contents. Alternate order, record raw logs and compare medians of producer/consumer TPS and P99. Disabled regression relative to A target <=3%, enabled relative to A target <=5%; also report C versus B. Report drop count and do not interpret dropped telemetry as complete coverage. No automatic threshold enforcement. No measured results yet. 

Clock anomalies are reported separately from correctness. Negative attempt durations are excluded from diagnostic P99; any detected anomaly invalidates the run for performance gates. The monotonic client observed consumer TPS includes startup and polling delay; persisted-span TPS remains diagnostic. summary.tsv records per-run validity and metrics; compare only matched valid runs. No automatic rerun or threshold enforcement.
