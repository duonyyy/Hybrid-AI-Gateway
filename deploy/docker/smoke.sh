#!/usr/bin/env bash
set -euo pipefail

# Isolated Docker Compose smoke test for the current gateway runtime.
# Preserves any existing user volumes (does not pass -v on cleanup).

project_name="${COMPOSE_PROJECT_NAME:-hybrid-ai-gateway-smoke-$$}"
pub_port="${GATEWAY_PORT:-18080}"
mgmt_port="${GATEWAY_MANAGEMENT_PORT:-18081}"

cleanup() {
  COMPOSE_PROJECT_NAME="$project_name" docker compose -f compose.fixture.yaml down >/dev/null 2>&1 || true
}
trap cleanup EXIT

export COMPOSE_PROJECT_NAME="$project_name"
export GATEWAY_PORT="$pub_port"
export GATEWAY_MANAGEMENT_PORT="$mgmt_port"
export GATEWAY_MODE="${GATEWAY_MODE:-fixture}"

docker compose -f compose.fixture.yaml up --build -d

ready=0
for _ in $(seq 1 40); do
  if curl -fsS "http://127.0.0.1:${mgmt_port}/readyz" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.25
done
if [ "$ready" -ne 1 ]; then
  docker compose -f compose.fixture.yaml logs gateway >&2 || true
  echo "gateway did not become ready" >&2
  exit 1
fi

curl -fsS "http://127.0.0.1:${mgmt_port}/healthz" | grep -q '"production_dispatch":false'
curl -fsS "http://127.0.0.1:${mgmt_port}/metrics" | grep -q 'gateway_production_dispatch_enabled 0'

# Public listener must never expose management metrics.
code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${pub_port}/metrics")"
if [ "$code" = "200" ]; then
  echo "public listener unexpectedly exposed /metrics" >&2
  exit 1
fi

echo "Docker Compose smoke passed (project=$project_name, mode=$GATEWAY_MODE)."
