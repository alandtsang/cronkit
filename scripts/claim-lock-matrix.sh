#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
out=$(mkdir -p "${MATRIX_OUTPUT:-claim-lock-matrix}" && cd "${MATRIX_OUTPUT:-claim-lock-matrix}" && pwd)
tmp=$(mktemp -d)
cleanup() {
  for mode in A B C D; do git -C "$root" worktree remove --force "$tmp/$mode" 2>/dev/null || true; done
  rm -rf "$tmp"
}
trap cleanup EXIT
base=c6d33f9e281119cc33dbbd48d459306782f676ca
instance=36d8a131825e89187bbd98bec2d75a98baed98ec
candidate=$(git rev-parse HEAD)
git worktree add --detach "$tmp/A" "$base"
git worktree add --detach "$tmp/B" "$instance"
git worktree add --detach "$tmp/C" "$candidate"
git worktree add --detach "$tmp/D" "$candidate"
python3 - "$tmp/C/store/mysql/claims.go" <<'PY'
import sys
from pathlib import Path
p=Path(sys.argv[1])
s=p.read_text()
old="SELECT state FROM cron_instances WHERE namespace = ? AND id = ? FOR SHARE"
assert s.count(old)==1
p.write_text(s.replace(old,old.replace("FOR SHARE","FOR UPDATE")))
PY
printf 'A=%s\nB=%s\nC=%s (instance reverted)\nD=%s\n' "$base" "$instance" "$candidate" "$candidate" > "$out/refs.txt"
for mode in A B C D; do
  cp "$tmp/$mode/store/mysql/claims.go" "$out/$mode-claims.go"
  cp "$root/scripts/observability-ab/ab_test.go.txt" "$tmp/$mode/integration/ab_test.go"
  cp "$root/scripts/observability-ab/candidate.go.txt" "$tmp/$mode/integration/ab_mode_test.go"
  (cd "$tmp/$mode/integration" && go test -run '^$' .)
done
round=0
for order in "A B D C" "B C A D" "C D B A" "D A C B"; do
  round=$((round+1))
  for mode in $order; do
    (cd "$tmp/$mode/integration" && AB_MODE=B go test -count=1 -timeout=15m -v -run '^TestTelemetryAB$' .) | tee "$out/$round-$mode.log"
    grep -q 'performance_valid=true' "$out/$round-$mode.log"
  done
done
python3 "$root/scripts/claim-lock-report.py" "$out" | tee "$out/comparison.txt"
# Separate diagnostic runs: sampling must not contaminate the timed matrix.
for mode in A B C D; do
  cp "$root/scripts/claim-lock-diagnostic.go.txt" "$tmp/$mode/integration/claim_lock_diagnostic_test.go"
  python3 - "$tmp/$mode/integration/ab_test.go" <<'PY'
import sys
from pathlib import Path
p=Path(sys.argv[1]);s=p.read_text()
old='consumerStart:=time.Now()'
assert s.count(old)==1
s=s.replace(old,'stopDiagnostic:=startClaimLockDiagnostic(t,ctx,db); defer stopDiagnostic(); '+old)
p.write_text(s)
PY
  (cd "$tmp/$mode/integration" && AB_MODE=B go test -count=1 -timeout=15m -v -run '^TestTelemetryAB$' .) | tee "$out/diagnostic-$mode.log"
done
