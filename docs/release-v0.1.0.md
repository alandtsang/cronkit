# v0.1.0 release notes

Initial embeddable Go scheduling SDK, targeting Go 1.19 and later.

Includes runtime job management, local execution history, bounded concurrency and queues, cooperative cancellation, memory leases, retry/backoff, middleware and best-effort lifecycle events.

Install: `go get github.com/alandtsang/cronkit@v0.1.0`.

Not included: durable scheduling, MySQL/Redis providers, cross-process deduplication, HTTP API, Web UI, or exactly-once execution. See [SDK usage](10-sdk-usage.md).

CI targets Go 1.19.13 and the latest stable Go version, including formatting, race tests, coverage, build and example smoke tests.
