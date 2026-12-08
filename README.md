# CronKit

A lightweight, embeddable, distributed cron job management toolkit for Go, powered by [robfig/cron/v3](https://github.com/robfig/cron), with pluggable storage and locking, manual triggers, dynamic scheduling, execution history, and an embedded Web UI.

> **Status:** architecture and API design phase. The Go SDK, distributed queue, and Web UI have **not yet been implemented**. Examples below are proposed APIs, not working code.

## Goals

- Embed in existing Go services; no mandatory control-plane deployment.
- Register business handlers in Go, manage schedules and execution at runtime.
- Support manual asynchronous dispatch, per-job pause/resume, and versioned configuration.
- Support pluggable MySQL / Redis distributed leases and persistent execution history.
- Provide HTTP management endpoints and an embedded Web UI, protected by host authentication.
- Explicitly document failure modes: **at-least-once recovery is not exactly-once business execution**.

## Architecture

```text
Go SDK / HTTP API / Web UI
           |
    Registry + Config Manager + Reconciler
           |
  robfig cron Scheduler + Manual Trigger
           |
     Persistent Trigger Queue
           |
   Workers -> Execution Engine -> Job Handler
           |
  Store (MySQL/SQLite/Memory) + Locker (MySQL/Redis/Memory)
```

Scheduler generates requests; the execution engine applies concurrency, leases, timeouts, retries, status transitions, and history. All time-based and manual requests share the same execution path.

## Documentation

- [Product scope](docs/01-product-design.md)
- [Architecture](docs/02-system-architecture.md)
- [SDK contracts](docs/03-sdk-interface-design.md)
- [Database design](docs/04-database-design.md)
- [Distributed semantics](docs/05-distributed-design.md)
- [Roadmap](docs/06-development-roadmap.md)
- [HTTP API](docs/07-http-api-design.md)
- [Web UI](docs/08-web-ui-design.md)
- [Testing](docs/09-testing-strategy.md)
- [Development rules](AGENTS.md)

## Intended deployment modes

| Store | Locker | Intended usage |
| --- | --- | --- |
| Memory | Memory | Development or single process only |
| SQLite | Memory | Single-instance persistence |
| MySQL | MySQL | Distributed services without Redis |
| MySQL | Redis | Distributed services with existing Redis |
| Custom | Custom | Implement the public contracts |

MySQL is the first production Store target. Redis is a Locker backend, **not** a replacement for the durable trigger queue.

## Initial roadmap

- **v0.1**: registry, robfig adapter, local execution, management operations, memory providers, tests.
- **v0.2**: MySQL Store and durable queue, MySQL/Redis lockers, distributed deduplication, leases, recovery.
- **v0.3**: HTTP API, embedded management UI, RBAC hooks, observability, audit.
- **v1.0**: contract tests, multi-instance fault tests, documented API guarantees.

See [ROADMAP.md](ROADMAP.md) for acceptance criteria.

## Non-goals (initial releases)

Arbitrary remote code execution, DAG workflows, shell script uploading, a mandatory standalone scheduler server, and unconditional exactly-once execution guarantees.

## License

Apache-2.0; see [LICENSE](LICENSE).

## Go compatibility

Target minimum Go version: **1.19**. This is a design requirement, not a verified build guarantee yet. Go 1.19 is no longer security-maintained; use a supported Go release in production. Pin direct and transitive dependencies to versions compatible with the minimum.
