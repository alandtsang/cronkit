# v0.4.0 Merge & Release Preparation — 2026-12-16

The owner accepted PR43 historical overhead risk for v0.4.0; defer optimization, retain the measured misses and original thresholds. No large performance replay. Separate explicit confirmation before PR45 merge and PR46 merge. No tag or release until separately authorized. See [joint sign-off](release-sign-off.md) and [draft notes](../release-v0.4.0.md).

## Current state and checkpoints

| Checkpoint | Status at preparation |
| --- | --- |
| MR01: final R01–R03 / PR43 dispositions | Accepted, recorded in sign-off and PR43 historical report (not remeasurement) |
| MR02: candidate CHANGELOG, README, release notes, upgrade/rollback and Demo verification plan | Prepared, unpublished; current stable install remains v0.3.0 |
| MR03: exact PR45 head, base and CI, confirm required settings/review | CI 7/7, mergeable; owner settings verification and explicit PR45 approval pending |
| MR04: PR45 merge commit, main tree/CI check | Pending approval |
| MR05: PR46 retarget and stacked diff check | Pending MR04 |
| MR06: exact new-base PR46 routine CI/tests, separate owner approval | Pending MR05 |
| MR07: PR46 merge then main tree/CI | Pending approval |
| MR08: exact merged SHA Demo candidate build and small functional acceptance | Planned, not run |
| MR09: final version metadata, release notes review and publication approval | HOLD; no tag/release |

Main base `c6d33f9e281119cc33dbbd48d459306782f676ca`, PR45 reviewed head `36d8a131825e89187bbd98bec2d75a98baed98ec`, PR46 last green sign-off head `963d602c31ba018168dcefff471d259faa178ee6`, both PRs open and mergeable. No unrelated base movement observed. No v0.4.0 tag or published release found at preparation. New docs-only preparation commit CI still to be checked. Main branch GET reports protected=false and no required status contexts; rulesets list empty; detailed protection API 403 from integration permission. Owner must verify actual controls, reviews and green checks; do not change protection settings or bypass failed checks.

### Merge order (manual decision gates)

1. Verify exact PR45 head unchanged, base main unchanged, all seven PR45 workflows success and docs-only PR46 successor checks sufficiently green; verify branch settings and obtain explicit owner approval **for PR45 only**. Merge PR45 via merge commit, preserving ancestry; no squash/rebase. Retain branch until PR46 retarget. Confirm new main tree equals reviewed PR45 tree, parent ancestry includes PR45 head, and required main CI passes. Do not deploy PR45-only intermediate.
2. Retarget PR46 to main only after confirming step 1. Compare main → PR46: no duplicate instance-lock change; expected job-lock change and private scheduler clock seam, tests/docs/workflows. Check PR46 base/merge SHA and green ordinary seven CI tasks, specifically invariant/reconcile integration logs. Stop if conflicts, unexpected diff, failing checks or changed production behavior; no force push. No release-perf or fault labels unless separate targeted evidence needed and authorized.
3. Obtain explicit owner approval **for PR46 only**, then merge via merge commit. Verify new main tree equivalence with approved PR46 head, both PR commits are in ancestry, all applicable main CI passes. Record merged SHA and run IDs. If merge changes reviewed production code, re-evaluate affected gate; no automatic heavy replay.
4. Run MR08 below. Finalize release notes with merged SHA and evidence; move v0.4.0 candidate changelog to version heading and set updated README install pin only when preparing the actual authorized publication (don't advertise a nonexistent tag as available). If a version-only follow-up commit is made, check its tree equivalence for runtime files and exact-head CI; record the final tag target. No tag or publication in this phase without separate owner permission.

### Verification of final merged SDK in Demo (small, exact pin)

Demo repository `alandtsang/cronkit-demo` currently main `2b7577119a8349b3d395f4e57facb607726ed331` (same harness as D1), `go.mod` pins v0.3.0. Do not modify its main or create a speculative release dependency. The existing Demo CI classifier runs full CI for a module pin or manual workflow dispatch, including performance/stability jobs; **do not push a temporary pin or dispatch that full workflow just to validate this candidate**. Use a disposable Docker-enabled CI runner/worktree or a separately reviewed explicitly gated small workflow instead. Current audit environment cannot run Docker; commands below are a post-merge acceptance plan, not observed results.

In a clean disposable checkout of Demo at the pinned SHA above with Git/Go/Docker Compose, on unused localhost ports (never a production DB), set `SDK_SHA` to the verified combined SDK main commit (full SHA, not a branch or unpublished tag). Run quality + existing functional scripts only:

```sh
set -eu
: "${SDK_SHA:?set verified combined SDK main full commit SHA}"
test "$(git rev-parse HEAD)" = 2b7577119a8349b3d395f4e57facb607726ed331
test -z "$(git status --porcelain)"
go get "github.com/alandtsang/cronkit@$SDK_SHA"
go mod tidy
go list -m -json github.com/alandtsang/cronkit > candidate-module.json
version=$(go list -m -f '{{.Version}}' github.com/alandtsang/cronkit)
short_sha=$(printf '%s' "$SDK_SHA" | cut -c1-12)
case "$version" in *-"$short_sha") ;; *) echo "unexpected SDK pseudo-version: $version"; exit 1;; esac
go vet ./...
go test -race ./...
go build -o /tmp/cronkit-demo-candidate ./cmd/demo
go version -m /tmp/cronkit-demo-candidate > candidate-build.txt
grep -F "github.com/alandtsang/cronkit" candidate-build.txt | grep -F "$version"
cp .env.example .env
export COMPOSE_PROJECT_NAME=cronkit-release-candidate DEMO_IMAGE=cronkit-demo-release-candidate:local
trap 'docker compose -f compose.yaml -f compose.acceptance.yaml down -v --remove-orphans' EXIT
docker build -t "$DEMO_IMAGE" .
cid=$(docker create "$DEMO_IMAGE")
docker cp "$cid:/usr/local/bin/demo" /tmp/cronkit-demo-candidate-image
docker rm "$cid"
go version -m /tmp/cronkit-demo-candidate-image > candidate-image-build.txt
grep -F "github.com/alandtsang/cronkit" candidate-image-build.txt | grep -F "$version"
docker compose -f compose.yaml -f compose.acceptance.yaml up -d --no-build
bash scripts/smoke-test.sh
bash scripts/acceptance-test.sh
```

Only run cleanup against the new disposable Compose project; never remove existing application/demo volumes. Record actual pinned module/pseudo-version and SDK SHA, image/build info, both script results and test log; inspect for skips/failures in relevant functional acceptance and verify smoke checks RBAC/Origin, persisted job list, duplicate request returns same trigger ID and successful execution. Ordinary SDK integration covers both lockers and targeted invariants. Candidate functional checks do not rerun D1/topology/pool/soak/load or establish performance thresholds; carry forward reviewed historical evidence. If a check fails, stop release prep, diagnose and fix narrowly. If Demo main changed, review diff and re-pin harness deliberately. No actual candidate pin in Demo main before SDK publish. After explicitly authorized SDK publication, update Demo dependency to released tag, check version pin and separately decide Demo v0.2.0 publication.

### Rollback and final gate

Review [JG04/JG06 runbook](release-sign-off.md), which covers migration identity, staged rollback, quiesce/lease and unknown business outcomes. Revert combined code in reverse merge order through reviewed PRs (PR46 then PR45), not destructive schema/data rollback. No automatic revert or deployment. Accepted R01/R02/R03/PR43 residuals carry into release notes; preserve original thresholds and follow-up work. Publication remains HOLD through MR09. Separate user confirmation for each merge and later tag/Release.


## MR03–MR05 execution checkpoint — 2026-12-16

- Owner explicitly authorized PR45 only, using a merge commit, with PR46 merge separately requiring owner approval. Pre-merge PR45 exact head 36d8a131825e89187bbd98bec2d75a98baed98ec and PR46 preparation head a16d4b6bb80819835986d52edc49ca5ed24f32af each had seven regular CI workflows success. Main branch summary returned protected=false, required contexts empty and rulesets empty, detailed classic protection endpoint 403; no protection settings changed or checks bypassed.
- PR45 merged into main at `c3d534f1a5cef1008820fce5e9e48adc68c5db4a`. Git commit parents exactly c6d33f9e281119cc33dbbd48d459306782f676ca and 36d8a131825e89187bbd98bec2d75a98baed98ec; tree fe4396bd8ad81fcdf9bf038752234b644e04f7e6 byte-identical to reviewed PR45 head. PR45 branch retained. Main push CI exact merge SHA: seven of seven workflows succeeded:

- Go: [49705351083](https://github.com/alandtsang/cronkit/actions/runs/49705351083) — success.
- Observability microbenchmarks: [49705351201](https://github.com/alandtsang/cronkit/actions/runs/49705351201) — success.
- Enqueue performance comparison: [49705351096](https://github.com/alandtsang/cronkit/actions/runs/49705351096) — success.
- Web: [49705351213](https://github.com/alandtsang/cronkit/actions/runs/49705351213) — success.
- Observability AB smoke: [49705351158](https://github.com/alandtsang/cronkit/actions/runs/49705351158) — success.
- Distributed integration: [49705351076](https://github.com/alandtsang/cronkit/actions/runs/49705351076) — success.
- Claim instance performance comparison: [49705351103](https://github.com/alandtsang/cronkit/actions/runs/49705351103) — success.

- PR46 retargeted to `main` at `c3d534f1a5cef1008820fce5e9e48adc68c5db4a` after main CI success. PR46 is open and mergeable; main differs from the old PR46 base only by the PR45 merge commit (identical tree). Re-compared main→PR46 audit head a16d4b6bb80819835986d52edc49ca5ed24f32af: 39 changed files, one behind (merge commit), 87 ahead; merge base is PR45 head. The changed-file inventory matches the pre-retarget comparison. Source inspection confirms instance FOR SHARE already present on main, job FOR UPDATE→FOR SHARE is the remaining Claim lock change and trigger FOR UPDATE SKIP LOCKED, claim token/state semantics unchanged. Private scheduler-clock seam and test/benchmark/docs changes remain as prior review; no unrelated main changes or production edits.
- Immediately after retarget, Actions returned only the prior PR46 exact-head runs against its old base; the reported synthetic merge ref still had the old base parent. This documentation-only checkpoint records the completed merge+retarget and deliberately triggers one ordinary pull_request synchronize CI batch on the new base. Verify all seven workflows and the actual checked-out PR merge parents/tree, including invariant/reconcile logs; do not reuse old-base green runs as new-base proof. No large experiment labels, no production source or workflow changes.
- MR03–MR05 complete; MR06 pending exact new-base CI and separate owner authorization. MR07–MR09 pending. PR46 has **not** been merged. No tag or Release.
