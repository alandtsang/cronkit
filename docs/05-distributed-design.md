# 05 — Distributed scheduling and locking

## Problem decomposition

Three distinct concerns must be handled separately:

1. **Scheduled deduplication:** the same nominal cron instant must not generate multiple durable scheduled requests.
2. **Queue ownership:** a worker must exclusively claim a particular trigger using a claim lease.
3. **Execution exclusivity:** a job configured for non-overlap must hold an independent execution lease while performing its handler.

A distributed lock alone cannot prevent **sequential** duplicate execution after one instance releases a lock.

## Scheduling

Initial distributed mode runs robfig/cron in each replica, with persisted dedup on `namespace + job_name + scheduled_at_utc`. The scheduler adapter must generate the **nominal scheduled instant**; using callback wall clock time for the key is incorrect. A design spike will verify exact cron semantics around delayed ticks, timezone/DST transitions, and process restart.

Per-job schedule updates are persisted with optimistic `config_version`; reconcilers poll and converge local entries. Trigger start rechecks the authoritative config version and enabled status.

## Durable dispatch

Manual trigger and scheduled callback both enqueue a Trigger. Manual requests accept an idempotency key; API success is `202 Accepted` once committed, not once executed.

Workers use bounded poll/claim transactions and short claim leases (token, owner, expiry). Completion requires matching claim token. Expired claims are recovered explicitly; attempts are recorded separately.

If a trigger names a target instance, do not reroute automatically without a documented policy.

## Locker contract

`Acquire(ctx, key, {owner, ttl}) -> Lease`. Lease supports `Token()`, `Renew(ctx, ttl)`, `Release(ctx)`, all guarded by ownership. Default non-blocking acquisition; fail closed on provider outages.

**Redis:** `SET key unique_token NX PX ttl`; Lua check-and-delete and check-and-PEXPIRE by token. A single Redis primary with asynchronous failover is not a hard global fencing guarantee. Document risks during failover and long process pauses.

**MySQL:** lease row keyed by lock name, transactional acquisition with a unique owner token and monotonically increasing fencing counter; renew and release conditionally by token and expiry. Use DB time. Do not hold a transaction for the duration of a job.

**Renewal:** periodically renew before expiry. On confirmed lease loss, cancel handler context and mark the attempt uncertain/failed as appropriate. Handler cancellation is cooperative; a stale handler might still act after lease loss. Protect critical external side effects with business idempotency and fencing where supported.

## Concurrency policies

- `allow`: may run different triggers in parallel; still dedup each scheduled instant and lease each claimed trigger.
- `forbid`: skip overlaps and record a skipped execution.
- `queue`: persist requests and wait until exclusion is free; limit backlog and retention.
- `replace`: defer until cooperative cancellation semantics are well-tested.

## Failure recovery

| Failure | Expected behavior |
| --- | --- |
| Store outage | Reject durable enqueue/claim; never bypass persistence |
| Locker outage | Do not run lock-required jobs |
| Worker crash | Claim expires and is recovered |
| Config edit races | Reject CAS conflict; revalidate before execution |
| Redis lease lost | Cancel context; stale handler risk remains |
| Side effect succeeded, completion failed | Record ambiguous outcome; avoid unconditional retry |
| All replicas offline at cron time | Missed schedules skipped by default until misfire support is added |

## Liveness

Instances register a unique instance ID and heartbeat (tentative 10s heartbeat/30s stale threshold). Drain state prevents new claims during shutdown; renew ongoing leases until handlers exit.

## Future directions

Leader election, explicit misfire catch-up, stronger fencing integrations, and standalone control plane remain optional enhancements.
