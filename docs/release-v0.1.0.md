# v0.1.0 release notes (candidate)

Initial embeddable Go scheduling SDK, targeting Go 1.19 and later.

Includes runtime job management, local execution history, bounded concurrency and queues, cooperative cancellation, memory leases, retry/backoff, middleware and best-effort lifecycle events.

Install after the tag is published: `go get github.com/alandtsang/cronkit@v0.1.0`.

Not included: durable scheduling, MySQL/Redis providers, cross-process deduplication, HTTP API, Web UI, or exactly-once execution. See [SDK usage](10-sdk-usage.md).

Before tagging: verify both CI matrix jobs, run gofmt, review race and coverage results, and merge the release candidate. Publish the tag and GitHub release only after acceptance.
