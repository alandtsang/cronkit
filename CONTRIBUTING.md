# Contributing

Thank you for helping build CronKit.

## Before coding

1. Read [AGENTS.md](AGENTS.md) and the relevant document in [docs/](docs/).
2. Open an issue or reference a milestone for nontrivial changes.
3. State which guarantees your change affects: schedule dedup, claims, execution leases, history or host authorization.

## Pull requests

- Keep changes bounded and backward-compatible where feasible.
- Include tests for state transitions and provider-specific behavior.
- Update docs whenever public APIs or failure semantics change.
- No unchecked public management endpoints, unchecked lock release, or silent fallback to in-memory storage.

## Formatting and testing

Use `gofmt`, `go vet`, `go test`, `go test -race` after implementation lands. Include MySQL/Redis integration tests when touching distributed providers.

## Security reports

Please avoid publishing sensitive details in public issues. Coordinate a private report with the repository maintainer through GitHub's private vulnerability reporting feature when it is enabled.
