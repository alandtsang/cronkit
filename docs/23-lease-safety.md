# Lease finalization and transaction safety

Claim and job renewal remain active through Complete. Lease failure cancels a separate finalization context, independent of handler timeout and shutdown. Successful Complete consumes the claim; a concurrent ErrClaimLost is expected and suppressed only after confirmed completion. Ambiguous completion is never retried by the executor. Failed or cancelled finalization leaves the claim for expiry recovery. This intentionally favors lost over reporting an unverified success. Job lock release follows renewal shutdown.

Renewal rejects successful responses that exceed the operation budget. Providers must honor contexts; no hard watchdog or exactly-once guarantee is provided. Separate job and claim leases cannot atomically fence a business side effect or a commit across Redis and MySQL.

MySQL Store exposes optional NewWithDeadlockClassifier(db, classify). For go-sql-driver/mysql callers, classify can use errors.As into *mysql.MySQLError and Number == 1213. Only Complete uses bounded replay (three total attempts, 10/20ms backoff), only for callback errors with rollback confirmed; Begin and Commit errors never replay. Default New preserves existing behavior. No new SDK dependency. Other transaction callbacks with accumulated outputs are not retried. Locker transactions are unchanged.

Regression test checks renewal during completion. Real deadlock and network fault testing, broader provider panic protection and shutdown improvements remain follow-up work.
