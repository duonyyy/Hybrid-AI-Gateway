#!/bin/sh
# Run in the isolated Go toolchain container, with PostgreSQL and Valkey peers.
set -u
mkdir -p /work
cp -r /repo/go.mod /repo/go.sum /repo/Makefile /repo/cmd /repo/internal /repo/migrations /repo/queries /repo/api /repo/tests /work/
cd /work
run() {
  name="$1"; shift
  printf '%s\n' "$*" > "/evidence/$name.command"
  "$@" > "/evidence/$name.log" 2>&1
  result=$?
  printf '%s\n' "$result" > "/evidence/$name.exit"
  echo "$name exit=$result"
}
run linux-environment sh -c 'go version; gcc --version; uname -a; go env CGO_ENABLED; cat /etc/os-release'
run linux-make-check make check
run linux-integration-parallel go test -tags=integration -race -count=1 -timeout=5m -v ./...
run linux-integration-serial go test -tags=integration -race -p=1 -count=1 -timeout=5m -v ./...
