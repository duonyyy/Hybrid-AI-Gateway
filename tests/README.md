<!-- L2 metadata: FILE_MANIFEST.json; verification status: TRACEABILITY_MATRIX.json. -->

# Tests

Run unit/contract tests with `go test -count=1 ./...`, and add `-race` when
CGO and a supported C compiler are available. Use `go vet -tags=integration ./...`
to include integration test source in static checks.

For real M2 database integration, install PostgreSQL 16+ and run from the repository root:

```sh
# All six M2 packages; use PG_BINDIR if PostgreSQL is not discoverable via pg_config.
bash tests/integration/run-postgres.sh -- -race
# Select packages and pass extra go test flags after --.
bash tests/integration/run-postgres.sh --package identity --package tenant -- -run TestPostgresIdentity
```

```powershell
./tests/integration/run-m2-postgres.ps1
./tests/integration/run-m2-postgres.ps1 -Packages identity,tenant -Race
./tests/integration/run-m2-postgres.ps1 -Packages governance -GoTestArgs @('-run','TestPublicationAndRevocation')
```

The runners create a new loopback-only cluster and never use an existing database
or caller-supplied DSN. They run packages serially (`-p=1`) to avoid cluster-role
initialization races; concurrency tests inside packages remain enabled. The
five-minute package timeout includes native gateway builds.

Logs and final test/cleanup status are saved per run under `evidence/local/postgres/`.
Cleanup verifies shutdown before deleting the generated cluster, including after
test failures. An uncertain shutdown leaves data intact and returns failure.
To retain a stopped cluster for inspection, use `--keep-cluster` (Bash) or
`-KeepCluster` (PowerShell). Do not delete a retained cluster until its server is
confirmed stopped. See [evidence policy](../evidence/README.md).

These M2 commands do not run Valkey integration. The M0 dependency suite under
`tests/integration` also requires `M0_TEST_VALKEY_URL` and an isolated
`M2_TEST_ADMIN_DSN`; absent dependencies are test failures, not passing skips.

Inference contract fixtures are synthetic payloads embedded in
`contract/inference/api_test.go` and `streaming_test.go`; no separate testdata
files, production credentials, private prompts or cloud calls are needed. Tests
exercise an OpenAI adapter against `httptest.Server`, with fragmented UTF-8 SSE,
tool deltas, known/unknown usage, terminal framing and disconnect cancellation.
See the evidence index for executed results rather than inferring success from
the presence of test files.
