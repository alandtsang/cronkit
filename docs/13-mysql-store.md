# MySQL Store: configuration and instances

New(db) accepts a caller-owned database/sql pool. Run Migrate first. Configure the driver to decode DATETIME as UTC (parseTime=true&loc=UTC for go-sql-driver/mysql). This stage implements JobStore and InstanceStore only; the composite Store assertion will be added with the queue and history implementation.

CreateJob validates serializable configuration and uses an atomic insert-or-existing operation. UpdateJob locks the current row, checks expectedVersion, increments it and returns the committed configuration. Database time supplies timestamps. Callers must ignore returned values when an error is present. The explicit durable concurrency policy must be forbid, allow or queue; the local SDK zero-value policy will need mapping at integration.

Instances have fresh IDs; heartbeat never creates a missing instance or changes draining back to online. Duplicate registration returns conflict when the existing row is observed; a concurrent insert race can return a raw driver duplicate-key error. Driver-specific error classification is deferred. Driver errors retain their cause, and commit errors can be ambiguous.

Transactions use READ COMMITTED and never run handlers. The provider validates byte lengths and cron syntax. No new driver dependency is required. Real MySQL tests for CAS races, duplicate registration, namespace isolation and transaction rollback are still required. TriggerStore and ExecutionStore are not implemented in this stage.
