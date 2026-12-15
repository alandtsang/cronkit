# Phase 2 evidence

User-provided local BenchmarkRecord, darwin/arm64, 12 logical CPUs indicated by benchmark suffix, five runs: 129.0, 121.8, 130.5, 167.0, 136.1 ns/op. Mean 136.88, median 130.5; all 0 B/op and 0 allocs/op; PASS in 9.373s. Includes time.Now, Record and channel receive. Not an end-to-end overhead measurement.

New tests inject database/sql driver errors to exercise begin, commit, rollback, confirmed deadlock and bounded retry. They do not simulate real MySQL lock contention. Handler tests exercise the telemetry wrapper, not the full executor finalizer. Parallel benchmarks cover full buffer and concurrent drain; report drops/op. Run gofmt before committing any subsequent changes.

Deadlock events now also classify non-replayed callback failures when telemetry and a classifier are configured and rollback is confirmed. Classifier must be pure, concurrency-safe and recognize only server-confirmed deadlock rollback. No new retry eligibility.

A/B/C comparison: see observability-ab.md. No end-to-end results yet.
