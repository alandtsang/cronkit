# MySQL Locker

Use locker/mysql.New with a caller-owned database/sql pool after applying store/mysql.Migrate. Configure parseTime=true and loc=UTC when using go-sql-driver/mysql. No new dependency is introduced.

Acquire serializes ownership changes using a permanent InnoDB row per key. An expired lease can be replaced; every successful acquisition increments fencing_token and creates a random 128-bit ownership token. Release clears ownership without deleting the row. Renew and Release lock the row before reading database time and reject missing, expired or mismatched ownership. Renew does not shorten a lease.

The optional locker.FencedLease interface exposes the epoch without changing existing Locker or Lease interfaces. Fencing only protects resources that atomically enforce the epoch. Never delete lock rows or reset counters while old writers may exist. Database restore or asynchronous failover can invalidate monotonicity; deployment must preserve committed ownership history.

Keys are 1–512 bytes, owners 1–128 bytes, TTL positive and exactly representable in microseconds. Context deadlines bound waiting for database operations subject to driver behavior. A commit or network error may be ambiguous. A successful response may arrive after lease expiry; callers must account for elapsed acquisition time and stop work on ownership loss. The existing manager does not yet expose fencing to handlers or compensate for acquisition latency. No exactly-once guarantee is provided.

Unit tests cover validation and metadata. Real MySQL contention, expiry, stale release, renewal, fencing monotonicity, failover and rollback tests remain required. No migration changes are needed.
