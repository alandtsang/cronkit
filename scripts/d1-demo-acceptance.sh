#!/usr/bin/env bash
set -euo pipefail
# Run only on a disposable CI runner. The Demo harness itself is unchanged.
: "${D1_DEMO:?}" "${D1_OUTPUT:?}" "${D1_JOBS:?}"
[[ "$D1_JOBS" =~ ^(1|10|100)$ ]]
export QUEUE_REQUESTS=10000 QUEUE_CONCURRENCY=20 BENCHMARK_JOBS="$D1_JOBS"
export BENCHMARK_POLL_MS=250 BENCHMARK_POOL=20 BENCHMARK_WORKERS=4 BENCHMARK_INSTANCES=2
export CI_REUSE_IMAGE=1 BENCHMARK_DIAGNOSTICS=0
mkdir -p "$D1_OUTPUT"
out=$(cd "$D1_OUTPUT" && pwd)
cd "$D1_DEMO"
test "$(git rev-parse HEAD)" = 2b7577119a8349b3d395f4e57facb607726ed331
git rev-parse HEAD > "$out/demo-sha.txt"
cp .env.example .env
cp go.mod "$out/baseline.go.mod"
cp go.sum "$out/baseline.go.sum"
export COMPOSE_PROJECT_NAME="cronkit-d1-${D1_JOBS}"
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml -f d1-resource.yaml)
# Enable the existing Demo resource endpoint on both variants.
cat > d1-resource.yaml <<'YAML'
services:
  app-1:
    environment:
      CRONKIT_SOAK_MODE: "1"
  app-2:
    environment:
      CRONKIT_SOAK_MODE: "1"
YAML
# Original harness uses its own compose arguments; apply resource env through
# a temporary, identical extension of its performance overlay.
cp compose.performance.yaml "$out/original-performance.yaml"
python3 - <<'PY'
from pathlib import Path
p=Path("compose.performance.yaml")
s=p.read_text()
assert s.count('CRONKIT_BENCHMARK_MODE: "1"')==2
p.write_text(s.replace('CRONKIT_BENCHMARK_MODE: "1"', 'CRONKIT_BENCHMARK_MODE: "1"\n      CRONKIT_SOAK_MODE: "1"'))
PY
compose=(docker compose -f compose.yaml -f compose.acceptance.yaml -f compose.performance.yaml)
sampler=""
cleanup(){
  if [[ -n "$sampler" ]]; then kill "$sampler" 2>/dev/null || true; wait "$sampler" 2>/dev/null || true; fi
  "${compose[@]}" down -v --remove-orphans
}
trap cleanup EXIT
for variant in baseline candidate; do
  cp "$out/baseline.go.mod" go.mod
  cp "$out/baseline.go.sum" go.sum
  if [[ "$variant" == candidate ]]; then
    go get github.com/alandtsang/cronkit@a4fb91f7a115d67d75a2e3d714bc067066c34937
    go mod tidy
  fi
  cp go.mod "$out/$variant.go.mod"
  cp go.sum "$out/$variant.go.sum"
  go list -m -json github.com/alandtsang/cronkit > "$out/$variant-module.json"
  export DEMO_IMAGE="cronkit-d1-$variant:local"
  docker build -t "$DEMO_IMAGE" .
  cid=$(docker create "$DEMO_IMAGE")
  docker cp "$cid:/usr/local/bin/demo" "$out/$variant-demo.bin"
  docker rm "$cid"
  go version -m "$out/$variant-demo.bin" > "$out/$variant-build.txt"
  rm "$out/$variant-demo.bin"
  version=$(go list -m -f '{{.Version}}' github.com/alandtsang/cronkit)
  grep -F "$version" "$out/$variant-build.txt"
  if [[ "$variant" == candidate ]]; then [[ "$version" == *a4fb91f7a115 ]]; else [[ "$version" == v0.3.0 ]]; fi
  docker image inspect --format '{{.Id}}' "$DEMO_IMAGE" > "$out/$variant-image.txt"
done
round=0
for order in "baseline candidate" "candidate baseline" "baseline candidate"; do
  round=$((round+1))
  for variant in $order; do
    export DEMO_IMAGE="cronkit-d1-$variant:local"
    cp "$out/$variant.go.mod" go.mod
    cp "$out/$variant.go.sum" go.sum
    export BENCHMARK_OUTPUT="$out/$round-$variant"
    mkdir -p "$BENCHMARK_OUTPUT"
    "${compose[@]}" down -v --remove-orphans
    "${compose[@]}" up -d --no-build --wait mysql redis
    "${compose[@]}" run --rm --no-deps migrate
    "${compose[@]}" up -d --no-build --no-deps app-1 app-2
    # Wait for all benchmark definitions before the immutable producer starts.
    for i in $(seq 1 90); do
      count=$("${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -NB cronkit -e "SELECT COUNT(*) FROM cron_jobs WHERE namespace=CHAR(99,114,111,110,107,105,116,45,98,101,110,99,104,109,97,114,107)"' 2>/dev/null || true)
      [[ "$count" =~ ^[0-9]+$ ]] && ((count>=100)) && break
      sleep 2
    done
    [[ "$count" =~ ^[0-9]+$ ]] && ((count>=100))
    (
      while true; do
        for id in $("${compose[@]}" ps -q app-1 app-2); do
          printf '%s %s ' "$(date -u +%FT%TZ)" "$id"
          docker exec "$id" wget -qO- http://127.0.0.1:8080/internal/soak || true
          printf '\n'
        done
        sleep 5
      done
    ) > "$BENCHMARK_OUTPUT/runtime.jsonl" 2>&1 & sampler=$!
    bash scripts/scaling-performance-test.sh | tee "$BENCHMARK_OUTPUT/run.log"
    kill "$sampler" 2>/dev/null || true; wait "$sampler" 2>/dev/null || true; sampler=""
    grep -q 'CONSUMER triggers=10000 success=10000' "$BENCHMARK_OUTPUT/run.log"
    grep -q "JOBS distinct=$D1_JOBS" "$BENCHMARK_OUTPUT/run.log"
    "${compose[@]}" exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -NB cronkit' <<'SQL' > "$BENCHMARK_OUTPUT/correctness.tsv"
SELECT COUNT(*), COUNT(DISTINCT e.trigger_id), SUM(e.attempt=1 AND e.state='success' AND e.finished_at>=e.started_at AND t.state='completed') FROM cron_executions e JOIN cron_triggers t ON t.id=e.trigger_id WHERE t.namespace='cronkit-benchmark' AND t.requested_by LIKE 'scaling-%';
SQL
    grep -qx $'10000\t10000\t10000' "$BENCHMARK_OUTPUT/correctness.tsv"
    "${compose[@]}" logs --no-color > "$BENCHMARK_OUTPUT/compose.log"
    "${compose[@]}" down -v --remove-orphans
  done
done
