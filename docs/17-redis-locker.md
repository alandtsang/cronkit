# Redis Locker

The provider uses go-redis/v9 v9.5.1 (Go 1.19 baseline). New accepts a caller-owned Client or ClusterClient and a reserved nonempty key prefix. Use a consistent prefix across instances and do not share the keyspace with unrelated writers. Owner is validated but not persisted; the random token identifies ownership.

Acquire uses SET NX with a millisecond TTL. Renew and Release execute single-key Lua scripts, comparing the token before modifying the key. Renewal never shortens a valid lease. TTL must be a positive whole number of milliseconds. Redis errors are returned rather than treated as contention. Missing or mismatched ownership returns ErrLost. The client is never closed by the provider.

No fencing token is exposed. Redis asynchronous replication, failover, eviction, clock changes and data loss can violate mutual exclusion. Use a dedicated noeviction deployment and choose a stronger coordination mechanism where stale writes are unacceptable. No exactly-once guarantee is provided. Client retries and network failures can leave ambiguous outcomes; a failed acquire may leave a key until TTL expiry. Elapsed-time checks reject responses arriving after the requested TTL but do not establish a full remaining-lease budget for the manager.

Tests use a fake command client to verify arguments and error mapping; they do not execute Lua. Real Redis tests for expiry, contention, stale release and renewal are required before release.

Run go mod tidy and commit go.mod and go.sum before merging; the dependency lockfile must be generated in a network-enabled environment.
