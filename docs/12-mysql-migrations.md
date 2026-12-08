# MySQL schema and migrations

Requires MySQL 8.0.16+ (enforced CHECK constraints), InnoDB and a selected database. The application supplies its own database/sql driver and pool. Call mysql.Migrate(ctx, db) before starting workers. The account needs CREATE, SELECT and INSERT privileges for this initial migration set. Runtime privileges will be documented with the provider.

Six domain tables and cron_schema_migrations are created. Identifiers use VARBINARY to preserve exact byte identity, including case and trailing spaces. Namespace/job/ID limits are 128 bytes, lock keys 512 bytes. Providers must validate these limits. Durations use signed nanoseconds to preserve Go duration precision; timestamps use UTC DATETIME(6). Future provider queries must use UTC_TIMESTAMP(6) and decode UTC timestamps (for go-sql-driver/mysql use parseTime=true and loc=UTC).

Migrations are embedded, ordered by filename, and checksummed. A database-scoped GET_LOCK on a dedicated connection serializes cooperating migrators. MySQL DDL implicitly commits, so each initial migration is a single replayable CREATE TABLE IF NOT EXISTS statement. Do not edit published migration files. Future ALTER migrations require explicit replay/recovery design. No automatic downgrade or destructive migration is provided.

Use a fresh database or an existing database exclusively managed by these migrations. CREATE TABLE IF NOT EXISTS does not validate a manually created table's shape; schema drift detection is not implemented. A migration error may leave some tables created; rerun after resolving the error. The advisory lock is not a distributed consensus mechanism across independent MySQL primaries.

The claim indexes support namespace/state/availability and job filtering; recovery uses namespace/state/lease expiry. Execution history indexes support stable timestamp/ID pagination. Foreign keys prevent orphan triggers and attempts, but retention must explicitly preserve dedup records. Lock rows must not be deleted casually because fencing counters must remain monotonic.

This PR does not implement runtime SQL or verify actual MySQL execution. Integration tests against MySQL, concurrent migrations, replay and checksum mismatch are required before the distributed release.
