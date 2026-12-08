# 08 — Embedded management UI

> Product specification; not yet implemented.

## Stack and deployment

React + TypeScript + Vite + Ant Design. Build static assets and embed them into the Go binary via `embed.FS`. No mandatory frontend runtime or reverse proxy. Serve below configurable base paths (e.g. `/cron/`).

## Routes and views

| Page | Main elements |
| --- | --- |
| Dashboard | Counts, latest failures, success rate, queue delays |
| Jobs | Filter/search, status, cron, next run, manual trigger, pause/resume |
| Job detail | Effective config/version, cron preview, attempts, edit dialog |
| Executions | Filtered timeline/list with status, duration, trigger type |
| Execution detail | Attempt, instance, error, retry chain, sanitized result |
| Instances | Online/draining/stale replicas, heartbeat and job availability |
| Audit logs | Who changed what, when, before/after versions |

## Essential UX

- Confirmation before triggering destructive or high-risk handlers.
- Pause/resume reflects persisted effective state, not only browser local state.
- Clear distinction between accepted, running, succeeded, failed, skipped and lost.
- Cron editor validates timezone and previews next occurrences; show DST behavior.
- Conflict UI informs user when `version` is stale and allows refreshing.
- Never imply timeout always stops the underlying handler.
- UI access must inherit host auth and namespace-specific authorization.

## Build / testing

Frontend unit tests, accessible controls, responsive layout, API contract tests and end-to-end interaction tests before declaring management features complete.
