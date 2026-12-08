# Instructions for contributors and coding agents

CronKit is a general-purpose Go library, **not** a domain-specific scheduler. Prefer correctness and stable interfaces over feature count.

## Architecture invariants

1. Use `robfig/cron/v3` behind an internal Scheduler adapter; never expose `cron.EntryID` as a persistent job ID.
2. Persist job identity as `namespace + job_name`; handlers remain registered code, never serialized to storage.
3. Persist runtime config separately from code defaults. Existing persisted config wins on restart; modify with optimistic version checks.
4. Cron and manual invocation must enqueue durable trigger requests through the same Executor path in distributed mode.
5. A distributed mutex prevents **overlap**, not duplicate sequential executions. Use unique persisted scheduled-trigger keys as well.
6. Model trigger claim leases separately from job execution leases; check tokens before finalizing state.
7. No Go mechanism can forcibly kill arbitrary handlers. Honor `context.Context`; never claim timeout implies immediate stop.
8. A crash after an external side effect but before status persistence produces an ambiguous outcome. Require business idempotency for safe automatic replay.
9. Do not execute without a required lock on lock-provider failure; do not silently downgrade from durable to in-memory mode.
10. Use UTC for persistence; named time zones only for schedule calculation and presentation. Document DST behavior.
11. Keep public Store, Locker, and Observer contracts small, explicit, and provider-neutral. Require atomic high-level queue operations.
12. Authn/authz must be provided or explicitly configured by the host. No public unauthenticated management endpoints by default.

## Code layout (target)

- root package: public Manager/Job/Option/Error APIs
- `internal/registry`, `scheduler`, `executor`, `dispatcher`, `reconciler`, `instance`
- `model/`: stable data types
- `store/`: interface + optional MySQL, SQLite, Memory providers
- `locker/`: interface + optional MySQL, Redis, Memory providers
- `observer/`, `api/`, `web/`, `migrations/`, `examples/`, `tests/`

Do not create empty directories without tracking files; introduce implementation packages as they are built.

## Development workflow

- Consult `docs/` before implementation; update design docs for behavioral changes.
- Add unit, contract, and integration tests for new provider implementations.
- Keep migrations versioned and additive; avoid silent destructive schema changes.
- Always check repository status and existing work before modifying files.
- Do not claim a draft design or sample API is production-ready.
- Run `gofmt`, `go vet`, `go test`, and `go test -race` where practical.
- Use conventional commits such as `feat:`, `fix:`, `docs:`, `test:`.
- Prefer small reviewable PRs; preserve backward compatibility after v1.0.

## Go version compatibility

- Target `go 1.19` in the future go.mod; avoid APIs introduced later (including log/slog, errors.Join, context.WithCancelCause, newer ServeMux patterns and sync.OnceValue).
- Use a small Logger interface with a standard log adapter; allow host adapters. Use compatible routing and cancellation patterns.
- Verify all direct and transitive dependency Go requirements; isolate optional providers if needed. Do not silently raise the minimum version.
- Once implementation exists, require build and tests on Go 1.19.13 and a maintained Go release in CI. Go 1.19 is a compatibility target, not a production security recommendation.
