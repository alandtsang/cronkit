# CronKit

An embeddable cron job management toolkit for Go, powered by [robfig/cron/v3](https://github.com/robfig/cron).

**Release version: v0.4.0.** Local SDK, durable MySQL scheduling, MySQL/Redis leases, authenticated HTTP management API and embedded Web UI. See [GitHub Releases](https://github.com/alandtsang/cronkit/releases) for publication status.

**v0.4.0 highlights:** MySQL Enqueue/Claim contention improvements, optional operation telemetry, transaction and clock reliability acceptance. See [release notes](docs/release-v0.4.0.md) and [upgrade/rollback guidance](docs/v0.4.0/release-sign-off.md).

## Install

Install the version below once its tag is published (otherwise use v0.3.0).

```sh
go get github.com/alandtsang/cronkit@v0.4.0
```

Minimum target: Go 1.19. CI tests Go 1.19.13 and stable. Go 1.19 is no longer security-maintained; prefer a supported version in production.

## Quick start

```go
package main

import (
    "context"
    "log"
    "time"

    "github.com/alandtsang/cronkit"
)

func main() {
    m := cronkit.New()
    ctx := context.Background()
    if err := m.Register(cronkit.JobDefinition{
        Name: "sync", Schedule: "*/5 * * * *", Enabled: true,
        Timeout: 10 * time.Second,
        Handler: func(ctx context.Context) error {
            log.Println("sync")
            return nil
        },
    }); err != nil { log.Fatal(err) }
    if err := m.Start(ctx); err != nil { log.Fatal(err) }
    if _, err := m.Trigger("sync"); err != nil { log.Fatal(err) }
    if err := m.Shutdown(ctx); err != nil { log.Fatal(err) }
}
```

## Implemented features

- Five-field cron expressions, timezone support, manual asynchronous triggers.
- Per-job pause/resume and version-checked schedule updates.
- Local bounded execution history, worker capacity and pending queue.
- Forbid (default), Allow and Queue concurrency policies.
- Cooperative cancellation and timeout, panic recovery.
- Pluggable lease interface and in-process memory locker.
- Opt-in fixed/exponential retry with jitter and attempt history.
- Middleware, execution context metadata, bounded asynchronous observers and local stats.

See [SDK usage and limitations](docs/10-sdk-usage.md) and [basic example](examples/basic/main.go) and [advanced example](examples/advanced/main.go).

## Distributed mode

See the [distributed quick start and operational limitations](docs/27-distributed-usage.md). The durable manager supports persisted configuration, asynchronous manual requests, scheduled deduplication, execution history, instance heartbeats and expired claim recovery. It is not an exactly-once execution system.

## Management API and Web UI

Mount `management.NewWebHandler` on a host HTTP server to inspect durable jobs, edit schedules, pause/resume, trigger, view execution history, instances and audit logs. The compiled frontend is embedded in Go; consumers need no Node.js. Authentication is host-provided and defaults to deny; mutations require audit and host verification. See the [management quick start](docs/41-management-usage.md) and [OpenAPI description](management/openapi.json).

## Roadmap

- v0.2: durable MySQL store/queue, MySQL and Redis lockers, distributed deduplication and recovery (implemented in v0.2.0).
- v0.3: HTTP API, Web UI, authentication hooks, sampled metrics and audit (implemented; see limitations).
- v0.4: performance and transaction reliability candidate, optional [operation telemetry](docs/v0.4.0/observability-usage.md) (implemented; bounded acceptance and residual risks documented in the release notes).
- v1.0: stable contracts and production fault testing.

The [architecture](docs/02-system-architecture.md), [SDK design](docs/03-sdk-interface-design.md), [database design](docs/04-database-design.md), [distributed design](docs/05-distributed-design.md) and [API design](docs/07-http-api-design.md) include future targets, not current API guarantees. The distributed usage guide describes the implemented API.

## License

Apache-2.0; see [LICENSE](LICENSE).
