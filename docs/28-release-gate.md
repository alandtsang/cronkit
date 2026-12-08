# Final release gate

Run TestRealCompletionDeadlockRetry and TestActualCronBoundary against disposable MySQL 8 using the integration root account. The former uses actual InnoDB row-lock waits and checks a classified 1213 and committed retry outcome. It assumes default deadlock detection, visible performance_schema lock metadata and InnoDB choosing the smaller transaction as victim. The latter crosses a real minute boundary with two managers after a persisted schedule change and resume. It checks one scheduled row and one successful execution; it does not independently prove both schedulers attempted enqueue or observe a paused minute boundary.

Run the full integration suite and both Go CI versions before tagging. Network partitions, failover, noncooperative handlers and production load remain limitations. Candidate version documentation must be finalized after acceptance, before tagging.
