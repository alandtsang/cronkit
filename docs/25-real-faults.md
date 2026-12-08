# Real service fault tests

TestRedisClientLossAndLongRenewal uses real MySQL and Redis. It closes the caller-owned Redis client while a handler is running, checks cancellation and recovery to lost, and separately checks that a handler running beyond its original TTL still excludes a competing Redis lease acquisition. Client close is not a network partition or server failover. Redis KEYS is restricted to a unique test prefix on the disposable integration server.

TestProcessExitRecovery launches the integration test binary as a subprocess, claims a real trigger, and exits without completion or cleanup. The parent recovers the abandoned claim and checks history. This tests process exit, not SIGKILL of a running business handler.

Run the existing integration workflow. No runtime changes. Real MySQL deadlock retry, network partition, scheduled boundary and cross-instance configuration synchronization remain unverified; do not treat these tests as production certification.
