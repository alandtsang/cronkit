# Background provider panic isolation

Durable worker claim, heartbeat, drain heartbeat, schedule reconciliation and scheduled enqueue now convert provider panics into errors at the individual operation boundary. Failed operations are not immediately replayed; normal polling continues. A claim with an ambiguous result is left for expiry recovery. A successful claim returned after shutdown cancellation is not executed.

Shutdown remains cooperative: it cancels running handlers, waits for workers and drain heartbeat, and returns the drain error (including a recovered panic). It is not a hard deadline for providers or handlers ignoring context. Synchronous public API calls are not universally panic-isolated. OnError must return promptly.

The new test injects claim, heartbeat, reconciliation and drain panics and checks subsequent polling and repeated Shutdown. Scheduled enqueue panic isolation is implemented but not directly tested here.

Remaining gaps: real MySQL deadlock retry, network partition, actual cron boundary and cross-instance reconciliation integration, and noncooperative provider/handler behavior. These must remain explicit release limitations.
