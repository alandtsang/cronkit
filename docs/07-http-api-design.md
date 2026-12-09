# 07 — HTTP API design

> Original proposed v1 REST surface; not implemented. The [v0.3 implementation plan](30-v0.3-management-plan.md) supersedes conflicting details, including trigger response and deferred endpoints.

Use standard `net/http` with a mountable handler. Host supplies authentication and authorization; default behavior must not expose management endpoints publicly.

## Jobs

| Method | Path | Operation |
| --- | --- | --- |
| GET | /api/v1/jobs | List jobs; filter/paginate |
| GET | /api/v1/jobs/{name} | Job details |
| PATCH | /api/v1/jobs/{name} | Update runtime config with expected version |
| POST | /api/v1/jobs/{name}/pause | Disable future scheduled starts |
| POST | /api/v1/jobs/{name}/resume | Re-enable |
| POST | /api/v1/jobs/{name}/trigger | Async durable dispatch |
| POST | /api/v1/jobs/{name}/reset | Explicitly restore code defaults |
| GET | /api/v1/jobs/{name}/executions | Job history |
| POST | /api/v1/schedules/preview | Cron validation and future times |

## Executions / operations

- `GET /api/v1/executions`
- `GET /api/v1/executions/{id}`
- `POST /api/v1/executions/{id}/cancel` (cooperative, later milestone)
- `POST /api/v1/executions/{id}/retry`
- `GET /api/v1/instances`
- `GET /api/v1/instances/{id}`
- `GET /api/v1/audit-logs`
- `GET /api/v1/dashboard`

Namespace may be inferred from trusted server config or an authorized route, not from unchecked user input.

## Manual trigger

```http
POST /api/v1/jobs/data_sync/trigger
Idempotency-Key: e760317e-3086-4ff0-b3f3-5462f29b47a1
Content-Type: application/json

{"reason":"operator-request","allow_paused":false}
```

Successful durable acceptance: `202 Accepted` with `trigger_id` and persisted trigger state (execution ID is assigned only on claim). No promise that handler has run.

## Status codes

- 400: invalid cron, schema or options
- 401/403: missing or insufficient authorization
- 404: unknown or unavailable registered handler
- 409: config-version conflict / invalid state
- 429: request or queue backpressure
- 503: Store/Locker unavailable; do not fall back to direct execution

## Safety

All mutating operations require host-bound identity and audit. Validate idempotency keys, rate limit trigger endpoints, avoid exposing stack traces or secrets, support configurable UI base path and CSRF-safe auth scheme.
