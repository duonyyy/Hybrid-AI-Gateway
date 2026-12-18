
#!/usr/bin/env bash
set -euo pipefail
# Requires locally installed PostgreSQL 16+ and Go; starts an isolated cluster.
# Never use a production database. The integration suite creates/drops databases.
pg_bindir="${PG_BINDIR:-$(pg_config --bindir)}"
test_root="$(mktemp -d)"
test_port="${M2_TEST_PORT:-55439}"
cleanup() {
  if [[ -n "${pg_process:-}" ]]; then
    kill "$pg_process" 2>/dev/null || true
    wait "$pg_process" 2>/dev/null || true
  fi
  rm -rf "$test_root"
}
trap cleanup EXIT
"$pg_bindir/initdb" -D "$test_root/data" -A trust > "$test_root/init.log" 2>&1
"$pg_bindir/postgres" -D "$test_root/data" -h 127.0.0.1 -p "$test_port" \
  -c unix_socket_directories='' -c log_statement=none -c log_min_error_statement=panic \
  -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0 \
  > "$test_root/server.log" 2>&1 &
pg_process=$!
export M2_TEST_ADMIN_DSN="postgres://$(id -un)@127.0.0.1:$test_port/postgres?sslmode=disable"
for _ in {1..100}; do
  if "$pg_bindir/pg_isready" -h 127.0.0.1 -p "$test_port" -q; then break; fi
  if ! kill -0 "$pg_process" 2>/dev/null; then cat "$test_root/server.log"; exit 1; fi
  sleep 0.05
done
"${GO:-go}" test -tags=integration -count=1 "$@" ./internal/governance ./internal/configuration ./internal/audit ./internal/catalog ./internal/identity ./internal/tenant
