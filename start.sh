#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"
export GATEWAY_MODE="${GATEWAY_MODE:-fixture}"
if command -v go >/dev/null 2>&1; then
  exec go run -buildvcs=false ./cmd/gateway
fi
echo "Install Go 1.26.11, or run docker compose up --build." >&2
exit 1
