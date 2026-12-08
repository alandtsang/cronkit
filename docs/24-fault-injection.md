# Fault and regression coverage

Root tests inject claim renewal loss, job renewal loss, and ambiguous completion responses using fake providers. They verify cooperative handler cancellation, suppressed completion after lease loss, and no executor-level replay. They do not simulate a real network partition or a committed transaction.

Integration tests exercise real MySQL retry state transitions, stale claim rejection, history pagination, paused enqueue rejection and concurrent config CAS. Run using the existing integration Compose workflow.

Remaining release gaps: real deadlock injection and classifier retry verification, actual process kill and network interruption, real scheduled boundary and cross-instance reconciliation, full provider panic isolation, graceful shutdown and long-running lease stress. Existing expiry recovery tests model abandoned claims, not process termination. No production reliability or exactly-once claim is made. No runtime changes or new dependencies in this PR.
