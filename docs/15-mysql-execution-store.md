# MySQL ExecutionStore

The MySQL provider now implements the full durable store.Store interface. GetExecution scopes lookup by namespace and ID. ListExecutions supports optional job and trigger filters, descending started_at/id order, and keyset pagination. Default page size is 100; maximum is 1000. A limit+1 lookahead determines whether another page exists.

Cursors are versioned base64url JSON containing the filter scope and last returned timestamp and binary ID. They are opaque API values, not signed authorization credentials. Changing namespace or filters invalidates the cursor; changing page size is allowed. All SQL values are bound parameters. Authorization remains the responsibility of the host application.

Pagination is not a cross-request snapshot. Newer executions may appear only on a refreshed first page; concurrent deletion or backdated insertion can affect results. Running executions have a zero FinishedAt. Database timestamps must be decoded as UTC.

The existing namespace/time and namespace/job/time indexes support the main history queries. Trigger filtering can use the trigger/attempt unique index; verify query plans with representative data before adding indexes. No migration changes are made.

Unit tests cover cursor round trips, binary IDs, scope checks and query construction. Real database tests of scanning, pagination, concurrent writes and full store contracts remain necessary before production use.
