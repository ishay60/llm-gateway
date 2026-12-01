#!/usr/bin/env bash
# Runs fakeprovider + gateway + k6 locally. Never touches a paid API.
#
#   tests/load/run.sh                 # baseline, non-streaming
#   STREAM=1 tests/load/run.sh        # streaming
#   RACE=1 tests/load/run.sh          # gateway built with -race (slower; finds concurrency bugs)
#   FAKE_FLAGS="-p429 0.05 -p5xx 0.02" tests/load/run.sh
#
# SKELETON: works end to end for the baseline; TODO(ishay) items are marked.
set -euo pipefail
cd "$(dirname "$0")/../.."

CONFIG=tests/load/config.loadtest.yaml
mkdir -p tests/load/results bin

# Guard 1: no real provider host in the config.
if grep -Eq 'api\.openai\.com|api\.anthropic\.com|api\.cohere\.(ai|com)' "$CONFIG"; then
  echo "refusing: $CONFIG references a real provider" >&2; exit 1
fi
# Guard 2: real keys in the environment would override the dummy key (config.bindEnvVars).
unset OPENAI_API_KEY ANTHROPIC_API_KEY COHERE_API_KEY

BUILD_FLAGS=()
[[ "${RACE:-0}" == "1" ]] && BUILD_FLAGS+=(-race)
go build "${BUILD_FLAGS[@]}" -o bin/llm-gateway-loadtest ./cmd/gateway
go build -o bin/fakeprovider ./tests/load/fakeprovider

cleanup() { kill "${FAKE_PID:-}" "${GW_PID:-}" 2>/dev/null || true; }
trap cleanup EXIT

# shellcheck disable=SC2086
bin/fakeprovider -addr 127.0.0.1:8099 ${FAKE_FLAGS:-} > tests/load/results/fakeprovider.log 2>&1 &
FAKE_PID=$!
bin/llm-gateway-loadtest -config "$CONFIG" > tests/load/results/gateway.log 2>&1 &
GW_PID=$!

for _ in $(seq 1 50); do
  curl -fsS http://127.0.0.1:8080/health >/dev/null 2>&1 && break
  sleep 0.2
done

# TODO(ishay): snapshot /metrics before and after, and record go version, CPU model, core count,
# GOMAXPROCS, fake flags and git SHA next to the k6 result so the run is reproducible.
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
RESULTS="tests/load/results/run-$STAMP.json" STREAM="${STREAM:-0}" \
  k6 run tests/load/k6/gateway_capacity.js

curl -fsS http://127.0.0.1:8099/stats || true
# The gateway log holds panics such as "concurrent map writes" or race reports if RACE=1.
grep -E 'panic|DATA RACE|fatal error' tests/load/results/gateway.log && echo "^ gateway failures above" || true
