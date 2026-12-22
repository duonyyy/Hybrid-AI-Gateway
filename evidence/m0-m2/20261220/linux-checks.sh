#!/bin/sh
# Run in the isolated Go toolchain container, with PostgreSQL and Valkey peers.
set -u
export GOTOOLCHAIN=go1.26.12
mkdir -p /work
cp -r /repo/go.mod /repo/go.sum /repo/Makefile /repo/cmd /repo/internal /repo/migrations /repo/queries /repo/api /repo/tests /work/
cd /work
go run tests/contract/admin/generate.go || exit 1
cp api/openapi/admin-m2.yaml /evidence/admin-m2-generated.json
out=/evidence/verified
mkdir -p "$out"
run() {
  name="$1"; shift
  date -u +%FT%TZ > "$out/$name.started"
  printf '%s\n' "$*" > "$out/$name.command"
  "$@" > "$out/$name.log" 2>&1
  result=$?
  printf '%s\n' "$result" > "$out/$name.exit"
  date -u +%FT%TZ > "$out/$name.finished"
  echo "$name exit=$result"
}
run linux-environment sh -c 'go version; gcc --version; uname -a; go env CGO_ENABLED; cat /etc/os-release'
run linux-format sh -c 'test -z "$(gofmt -l cmd internal tests migrations)"'
run linux-make-check make check
run linux-unit go test -count=1 -timeout=90s -v ./...
run linux-race go test -race -count=1 -timeout=5m -v ./...
run linux-integration-serial go test -tags=integration -race -p=1 -count=1 -timeout=5m -v ./...
run linux-vuln go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...
