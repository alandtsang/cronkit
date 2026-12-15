#!/usr/bin/env bash
set -euo pipefail
: "${CRONKIT_MYSQL_DSN:?use a disposable MySQL database}"
root=$(git rev-parse --show-toplevel)
base=${BASE_REF:-8d9cfea80b93f73a42f28b89863d7f480091b150}
candidate=$(git rev-parse HEAD)
out=${AB_OUTPUT:-$(mktemp -d)}
mkdir -p "$out"
out=$(cd "$out" && pwd)
tmp=$(mktemp -d)
cleanup() {
  git -C "$root" worktree remove --force "$tmp/base" 2>/dev/null || true
  git -C "$root" worktree remove --force "$tmp/candidate" 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
git -C "$root" worktree add --detach "$tmp/base" "$base"
git -C "$root" worktree add --detach "$tmp/candidate" "$candidate"
for dir in base candidate; do
  cp "$root/scripts/observability-ab/ab_test.go.txt" "$tmp/$dir/integration/ab_test.go"
  cp "$root/scripts/observability-ab/$dir.go.txt" "$tmp/$dir/integration/ab_mode_test.go"
done
printf 'base=%s\ncandidate=%s\n' "$base" "$candidate" > "$out/refs.txt"
echo "Reports: $out"
printf "round\tmode\tstatus\tmetrics\n" > "$out/summary.tsv"
for round in $(seq 1 "${AB_REPEAT:-3}"); do
  order="A B C"
  if (( round % 2 == 0 )); then order="C B A"; fi
  for mode in $order; do
    dir=candidate
    if [[ "$mode" == A ]]; then dir=base; fi
    if (cd "$tmp/$dir/integration" && AB_MODE="$mode" go test -count=1 -timeout=15m -v -run '^TestTelemetryAB | tee "$out/$round-$mode.log"; then
      metrics=$(grep "AB mode=" "$out/$round-$mode.log" | tail -1)
      status=valid
      if [[ "$metrics" != *"performance_valid=true"* ]]; then status=contaminated; fi
      printf "%s\t%s\t%s\t%s\n" "$round" "$mode" "$status" "$metrics" >> "$out/summary.tsv"
    else
      printf "%s\t%s\tfailed\tsee log\n" "$round" "$mode" >> "$out/summary.tsv"
      exit 1
    fi
  done
done
echo "Reports: $out"
 .) | tee "$out/$round-$mode.log"; then
      metrics=$(grep "AB mode=" "$out/$round-$mode.log" | tail -1)
      status=valid
      if [[ "$metrics" != *"performance_valid=true"* ]]; then status=contaminated; fi
      printf "%s\t%s\t%s\t%s\n" "$round" "$mode" "$status" "$metrics" >> "$out/summary.tsv"
    else
      printf "%s\t%s\tfailed\tsee log\n" "$round" "$mode" >> "$out/summary.tsv"
      exit 1
    fi
  done
done
echo "Reports: $out"
