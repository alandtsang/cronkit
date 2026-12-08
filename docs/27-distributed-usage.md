# Distributed SDK (v0.2 candidate)

Use Go 1.19 or newer, preferably a supported Go release, MySQL 8.0.16+ and optionally Redis. Until the release tag exists, use the candidate branch or main commit. After publication use go get github.com/alandtsang/cronkit@v0.2.0.

The application owns the database pool and Redis client. Install a compatible MySQL driver (integration uses github.com/go-sql-driver/mysql v1.7.1) and optionally go-redis/v9 v9.5.1. Use a DSN with parseTime=true&loc=UTC. Run migrations before starting workers. Each process needs a unique instance ID; all cooperating processes use the same namespace and consistent handlers, clocks and timezone data.

## MySQL store and MySQL locker

```go
package main

import (
    "context"
    "database/sql"
    "errors"
    "log"
    "os"
    "os/signal"
    "time"

    "github.com/alandtsang/cronkit"
    ml "github.com/alandtsang/cronkit/locker/mysql"
    ms "github.com/alandtsang/cronkit/store/mysql"
    driver "github.com/go-sql-driver/mysql"
)

func main() {
    if err := run(); err != nil { log.Fatal(err) }
}

func run() error {
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
    defer stop()
    db, err := sql.Open("mysql", os.Getenv("CRONKIT_MYSQL_DSN"))
    if err != nil { return err }
    defer db.Close()
    if err := ms.Migrate(ctx, db); err != nil { return err }
    s, err := ms.NewWithDeadlockClassifier(db, func(err error) bool {
        var e *driver.MySQLError
        return errors.As(err, &e) && e.Number == 1213
    })
    if err != nil { return err }
    l, err := ml.New(db)
    if err != nil { return err }
    m, err := cronkit.NewDurable(cronkit.DurableOptions{
        Store: s, Locker: l, Namespace: "example",
        InstanceID: os.Getenv("CRONKIT_INSTANCE_ID"),
        OnError: func(err error) { log.Print(err) },
    })
    if err != nil { return err }
    if err := m.Register(ctx, cronkit.JobDefinition{
        Name: "sync", Schedule: "*/5 * * * *", Timezone: "UTC",
        Enabled: true, Timeout: 10*time.Second,
        Handler: func(ctx context.Context) error {
            log.Print("sync")
            return ctx.Err()
        },
    }); err != nil { return err }
    if err := m.Start(ctx); err != nil { return err }
    <-ctx.Done()
    shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()
    return m.Shutdown(shutdown)
}
```

For a long-lived host, do not close provider clients after a timed-out Shutdown while workers may still be running. The example exits the process on error.

## Redis locker alternative

Keep the MySQL store; replace ml.New(db) with the following and replace the locker import with rl "github.com/alandtsang/cronkit/locker/redis" plus redis "github.com/redis/go-redis/v9".

```go
client := redis.NewClient(&redis.Options{Addr: os.Getenv("CRONKIT_REDIS_ADDR")})
defer client.Close()
l, err := rl.New(client, "cronkit:example:")
if err != nil { return err }
```

## Operations

- Register before Start. Persisted configuration overrides code defaults on restart.
- Trigger(ctx, name, requestID) enqueues asynchronously. Reuse the same request ID after an ambiguous response; use a new ID for a new request.
- Pause and Resume update persisted state; they do not terminate an already running handler.
- UpdateSchedule uses the current config version for CAS. Concurrent updates can return store.ErrConflict.
- Query execution history using Store.ListExecutions with namespace and cursor.
- Shutdown cancels the manager context, waits for workers and marks the instance draining. Handlers must cooperate.

## Safety and limits

Use idempotent handlers and downstream fencing where appropriate. MySQL fencing tokens are exposed by the locker, not automatically passed into handlers. Redis leases do not provide fencing and asynchronous failover can violate exclusivity. Claim recovery marks uncertain outcomes lost, not retried. No exactly-once guarantee. Durable Forbid skips contention; Allow permits parallel distinct triggers. Durable Queue and Replace are unsupported. No relative @every or catch-up replay. No retention automation, HTTP UI or authentication layer. Provider calls must respect context and OnError must return promptly.

## Acceptance

Run root go vet, go test -race, go build and the integration workflow on disposable MySQL/Redis. Verify Go 1.19.13 and stable CI before tagging. Existing tests cover real lease renewal, client close, abandoned subprocess claim, CAS, deduplication and stale tokens. Real MySQL deadlock replay, actual scheduled boundary, network partition/failover and complete shutdown fault coverage remain release limitations. Do not claim production certification.
