# 09 — Testing and reliability strategy

## Test layers

- Unit: cron expression/timezone parsing, job identity, config versioning, state transitions, concurrency strategies.
- Store contracts: create-if-absent, CAS update, unique dedup, atomic claim/finalize/retry, expired claim recovery, history pagination.
- Locker contracts: mutual exclusion, ownership-checked release, renewal, TTL expiry, stale token, context cancellation and outage response.
- Integration: MySQL 8, Redis, SQLite as available, ideally via Testcontainers-Go.
- Multi-instance: scheduling races, manual duplicate submit, leaderless config edits, stale claims.
- Fault injection: process kill, network partition, Redis failover, MySQL disconnect and delayed finalization.
- Performance: 100–1,000 registered jobs, queue throughput, history retention cleanup, query latency.
- UI/API: authenticated operations, `202`, `409`, filtering, audit, access-control checks.

## Critical acceptance tests

1. Ten competing schedulers enqueue only one trigger for one canonical scheduled instant.
2. A hundred concurrent acquires for one non-expired lease have only one owner.
3. Old lease token cannot release/renew a new holder's lease.
4. A trigger is only completed by its current claim token.
5. Paused configuration survives restart and prevents new scheduled starts.
6. Manual dispatch does not alter cron next-run schedule.
7. Handler panic becomes a persisted failure without taking down service.
8. Database or locker outage does not silently downgrade guarantees.
9. Crash after external side effect is surfaced as uncertain; avoid blind replay by default.
10. `go test -race ./...` passes for implemented packages.

## CI commands (once Go code exists)

```bash
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go test -tags=integration ./...
```

No automated tests can pass until the implementation and corresponding CI workflow are actually added.

## Go compatibility gate

Once code exists, run build, vet, unit and race tests on Go 1.19.13 and a maintained Go release. Check optional providers and transitive module requirements independently. Do not mark compatibility verified before these checks pass.
