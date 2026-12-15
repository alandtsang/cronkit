# Operation telemetry

Opt in with observe.New(4096), mysql.NewObserved(db, classifier, sink), and cronkit.NewDurableObserved(options, sink). Existing constructors and interfaces remain unchanged. Read sink.Events() in a caller-owned goroutine with context cancellation; export events to your monitoring system. No SDK callback runs on a lease-critical path. The receive-only channel is never closed by the SDK; stop the consumer after manager shutdown. Full buffer drops events; monitor sink.Dropped(). No raw errors, IDs or SQL arguments are emitted. Do not use arbitrary user values as labels.

Store events measure public operation latency including pool wait. Transaction events measure each attempt including begin/rollback/commit; commit_unknown means commit returned an error, not proof of rollback. Deadlock is reported for existing replay-safe classified rollback paths only; transaction_retry counts retry backoff completions. Other transaction errors are not classified as deadlocks. Worker claim is distinct from store claim; no_work includes stale cancellation and is not necessarily empty queue. Handler measures actual invocation including abnormal exit, not full execution. Acquire lease includes existing admission checks. No changes to SQL, retry eligibility or lease checks.

Telemetry is best effort, not audit. A consumer panic is outside SDK execution; caller must manage consumer lifecycle. Queue wait, scheduler lag and per-statement lock time remain follow-up diagnostics. Compare disabled/enabled matched benchmarks before claiming overhead targets.

Example:

```go
sink := observe.New(4096)
s, err := mysql.NewObserved(db, classifyDeadlock, sink)
// Handle err, configure options.Store = s.
m, err := cronkit.NewDurableObserved(options, sink)
// Handle err, start manager and consume sink.Events() in a separate goroutine.
```

Microbenchmark: go test -bench BenchmarkRecord -benchmem ./observe. This is not a substitute for matched end-to-end benchmarks.
