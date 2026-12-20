#!/usr/bin/env bash
# Shared M2 runner: isolated cluster, per-run evidence, verified shutdown before deletion.
set -euo pipefail

packages=()
test_flags=()
keep_cluster=false
while (($#)); do
  case "$1" in
    --package)
      case "${2:-}" in
        identity|tenant|catalog|governance|configuration|audit) packages+=("./internal/$2"); shift 2 ;;
        *) echo 'Expected --package identity|tenant|catalog|governance|configuration|audit' >&2; exit 2 ;;
      esac ;;
    --keep-cluster) keep_cluster=true; shift ;;
    --) shift; test_flags=("$@"); break ;;
    --help|-h)
      echo 'Usage: bash tests/integration/run-postgres.sh [--package NAME]... [--keep-cluster] [-- GO_TEST_FLAGS...]'
      echo 'Defaults to all six M2 packages. Requires PostgreSQL 16+ and Go.'
      exit 0 ;;
    *) echo "Unknown option: $1 (use --help)" >&2; exit 2 ;;
  esac
done
if ((${#packages[@]} == 0)); then
  packages=(./internal/identity ./internal/tenant ./internal/catalog ./internal/governance ./internal/configuration ./internal/audit)
fi
repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd -P)"
cd "$repo_root"
pg_bindir="${PG_BINDIR:-$(pg_config --bindir)}"
go_bin="${GO:-go}"
test_port="${M2_TEST_PORT:-55439}"
[[ "$test_port" =~ ^[0-9]+$ ]] && ((test_port > 0 && test_port < 65536)) || { echo 'Invalid M2_TEST_PORT' >&2; exit 2; }
pg_version="$("$pg_bindir/postgres" --version)"
go_version="$("$go_bin" version)"
mkdir -p "$repo_root/bin" "$repo_root/evidence/local/postgres"
bin_root="$(cd "$repo_root/bin" && pwd -P)"
run_root="$(mktemp -d "$bin_root/m2-postgres-XXXXXXXX")"
run_id="$(date -u +%Y%m%dT%H%M%SZ)-${run_root##*-}"
evidence_root="$repo_root/evidence/local/postgres/$run_id"
mkdir "$evidence_root"
data_path="$run_root/data"
test_exit=null
cleanup_status=not_started
json_string() {
  local value="$1"
  value="${value//\\/\\\\}"; value="${value//\"/\\\"}"
  value="${value//$'\n'/\\n}"; value="${value//$'\r'/\\r}"; value="${value//$'\t'/\\t}"
  printf '"%s"' "$value"
}
cleanup() {
  local result=$? status
  trap - EXIT INT TERM
  cleanup_status=not_initialized
  if [[ -f "$data_path/PG_VERSION" ]]; then
    if "$pg_bindir/pg_ctl" -D "$data_path" status >> "$evidence_root/lifecycle.log" 2>&1; then status=0; else status=$?; fi
    if ((status == 0)); then
      if ! "$pg_bindir/pg_ctl" -D "$data_path" -m fast -w stop >> "$evidence_root/lifecycle.log" 2>&1; then result=1; fi
    fi
    if "$pg_bindir/pg_ctl" -D "$data_path" status >> "$evidence_root/lifecycle.log" 2>&1; then status=0; else status=$?; fi
    if ((status == 3)) && [[ ! -f "$data_path/postmaster.pid" ]]; then cleanup_status=stopped; else cleanup_status=retained_shutdown_unverified; result=1; fi
  elif [[ -f "$data_path/postmaster.pid" ]]; then
    cleanup_status=retained_shutdown_unverified
    result=1
  fi
  [[ ! -f "$run_root/init.log" ]] || cp "$run_root/init.log" "$evidence_root/init.log"
  [[ ! -f "$run_root/server.log" ]] || cp "$run_root/server.log" "$evidence_root/server.log"
  if [[ "$cleanup_status" == stopped || "$cleanup_status" == not_initialized ]]; then
    if "$keep_cluster"; then
      cleanup_status=kept_stopped
    elif [[ "$run_root" == "$bin_root"/m2-postgres-* && ! -L "$run_root" && "$(cd "$run_root" && pwd -P)" == "$run_root" ]]; then
      if rm -rf -- "$run_root"; then cleanup_status=removed; else cleanup_status=retained_delete_failed; result=1; fi
    else
      cleanup_status=retained_unsafe_path
      result=1
    fi
  fi
  {
    printf '{"run_id":'; json_string "$run_id"
    printf ',"runner":"bash","postgres_version":'; json_string "$pg_version"
    printf ',"go_version":'; json_string "$go_version"
    printf ',"cluster_path":'; json_string "$run_root"
    printf ',"cleanup":'; json_string "$cleanup_status"
    printf ',"test_exit_code":%s,"exit_code":%s}\n' "$test_exit" "$result"
  } > "$evidence_root/result.json"
  printf '%s\n' "$run_id" > "$repo_root/evidence/local/postgres/latest.txt"
  echo "Evidence: $evidence_root; cleanup: $cleanup_status; exit: $result"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
"$pg_bindir/initdb" -D "$data_path" -U postgres -A trust --no-locale --encoding=UTF8 > "$run_root/init.log" 2>&1
printf "\nunix_socket_directories = ''\n" >> "$data_path/postgresql.conf"
"$pg_bindir/pg_ctl" -D "$data_path" -l "$run_root/server.log" \
  -o "-h 127.0.0.1 -p $test_port -c log_statement=none -c log_min_error_statement=panic -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0" -w start \
  > "$evidence_root/lifecycle.log" 2>&1
export M2_TEST_ADMIN_DSN="postgres://postgres@127.0.0.1:$test_port/postgres?sslmode=disable"
command=("$go_bin" test -tags=integration -p=1 -count=1 -timeout=5m -v "${test_flags[@]}" "${packages[@]}")
printf '%q ' "${command[@]}" > "$evidence_root/command.txt"
printf '\n' >> "$evidence_root/command.txt"
set +e
"${command[@]}" 2>&1 | tee "$evidence_root/tests.log"
pipeline_status=("${PIPESTATUS[@]}")
test_exit=${pipeline_status[0]}
set -e
((pipeline_status[1] == 0)) || exit 1
exit "$test_exit"
