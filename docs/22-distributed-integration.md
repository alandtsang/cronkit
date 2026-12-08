# Distributed integration baseline

Use Docker Compose v2 with --wait support. From the repository root:

    docker compose -f integration/compose.yaml up -d --wait
    cd integration
    go mod tidy
    CRONKIT_MYSQL_DSN='root:cronkit-test@tcp(127.0.0.1:13306)/cronkit?parseTime=true&loc=UTC' CRONKIT_REDIS_ADDR=127.0.0.1:16379 go test -race -count=1 -v -timeout=5m ./...
    cd ..
    docker compose -f integration/compose.yaml down -v

Dedicated nested module keeps the MySQL test driver out of the root SDK. Commit the generated integration/go.sum after local tidy. CI uses -mod=mod until checksums are committed. Only use disposable test databases: unique namespaces accumulate test rows; compose teardown deletes the test volume. Never point this suite at production.

Baseline tests: repeated migrations, 100 concurrent scheduled enqueues, 10 concurrent claims, renewal/completion/history, expired claim recovery, MySQL and Redis lock contention and stale tokens, fencing monotonicity, two managers with one manual idempotency key.

This is a first integration PR, not full release acceptance. Real scheduled boundary, retry, pagination across pages, CAS concurrency, network partitions, process crashes, renewal-through-completion, deadlock handling and stronger lease safety require follow-up. No claim of passing tests until executed. Root Go module unchanged.
