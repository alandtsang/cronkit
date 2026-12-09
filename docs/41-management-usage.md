# Management quick start (v0.3.0)

First configure and start a DurableManager using [distributed usage](27-distributed-usage.md). The management package does not own the manager lifecycle or database connection. Local Manager is not supported.

## Mount

In your host application, with an initialized manager and host authentication callback:

```go
backend, err := management.DurableBackend(manager)
if err != nil {
    return err
}
handler, err := management.NewWebHandler(backend, management.Options{
    Authenticate: authenticate,
})
if err != nil {
    return err
}
mux.Handle("/cron/", http.StripPrefix("/cron", handler))
```

Import github.com/alandtsang/cronkit/management and net/http. This snippet assumes mux, manager and authenticate already exist. Visit /cron/ (trailing slash). NewHandler provides API-only access. Static assets are public unless wrapped by host middleware; all API requests require authentication. Serve over TLS in production.

## Enable writes

Create a namespace-scoped audit provider using github.com/alandtsang/cronkit/management/mysql.NewAudit(db, namespace), after store migrations. Supply it as both Options.Audit and Options.AuditReader. Set Options.VerifyMutation to a host-owned request verifier. Never trust client-supplied identity or role headers. For cookie sessions enforce CSRF protection, including a trusted configured origin and appropriate cookie policy. The bundled browser client uses same-origin cookies and does not inject custom CSRF or bearer headers. If the host requires those headers, integrate a custom client or keep writes disabled. No default allow verifier is provided.

Viewer reads jobs, executions, instances, dashboard and metrics. Operator also triggers and pauses/resumes. Admin also edits configuration and reads audit. Optional Authorize can further restrict access. Use a separate handler per trusted namespace, with matching audit provider.

## API behavior

See [OpenAPI](../management/openapi.json). PATCH uses decimal-string expected_version; 409 requires refresh. Trigger requires Idempotency-Key and returns 202 with trigger_id, not execution success. Reuse the same key for retries of the same logical request; the UI does not automatically retry. Reconcile uncertain outcomes before another manual trigger. Audit attempted and accepted/outcome_unknown are separate records, not an atomic transaction. Execution errors are redacted. Dashboard samples at most 1000 attempts across seven UTC calendar days, and metrics are gauges; scrape one replica per namespace or deduplicate.

## Build and upgrade

Consumers install the tagged Go module; dist is checked in and embedded, no Node runtime or build required. Maintainers changing frontend source use Node 22, npm ci and npm run build in management/web, commit dist and lockfile changes, and pass Web CI. Upgrade from v0.2 using existing migrations and caller-owned providers; no new schema migration in v0.3. Lease-loss cancellation ordering is fixed in v0.3. Test upgrade in staging and back up persistent data. Go 1.19 is a compatibility target, not a security-maintained production version.

## Release gate

Confirm Go 1.19.13/stable, Web bundle consistency and Distributed integration pass for the exact release commit. Manually verify browser assets, navigation, CSP, actual host authentication and mutation verification. HTTP-to-worker execution with Redis and real failover remain separate verification gaps. Do not claim complete security certification or exactly-once execution.
