<!-- L2 metadata: FILE_MANIFEST.json; verification status: TRACEABILITY_MATRIX.json. -->

# Evidence

Latest recorded verification is indexed below. Reports describe the scope of each
run; command metadata records the environment, exit status and source hashes.

| Scope | Report | Command metadata |
|---|---|---|
| M1 contracts, providers and fixture runtime | [M1 report](m1/REPORT.md) | [M1 commands](m1/current/commands.json) |
| Latest full repository unit/vet checks and M2 PostgreSQL/runtime integration | [M2 report](m2/REPORT.md) | [M2 commands](m2/current/commands.json) |

The latest M2 run passed unit tests, vet and real PostgreSQL 18.6 integration on
Windows. Race detection remains blocked by unavailable CGO/compiler support.
The earlier PostgreSQL blocker in the M1 report was resolved for the M2 suite;
Valkey/Docker verification and formal M0 closure remain open. Publishing code
does not close milestone acceptance or enable production inference.

Remaining work is to prepare GCC/CGO for race checks, verify Valkey/Docker and
M0 prerequisites, and complete independent review and formal sign-off. Runtime
startup and configuration are documented in [the root README](../README.md);
there is no separate handoff document to maintain.

Files directly under m1/ outside current/ describe earlier runs and are not
evidence for the latest source. Raw *.log files are retained locally and ignored
by Git; committed command metadata must not be presented as the raw logs.

PostgreSQL runners now write each invocation to
`local/postgres/<UTC-time>-<unique-id>/`, with `tests.log`, startup/server logs
and `result.json`. `local/postgres/latest.txt` names the latest completed run,
including failures. Existing `m1/current/` and `m2/current/` records are not
overwritten. The entire `local/` directory is ignored by Git.

Legacy M1 backups and exit-code sidecars are under
`local/legacy/m1-20261219T064329Z/`; `inventory.json` records original paths,
sizes and verified hashes. Removed legacy cluster logs and shutdown checks are
under `local/legacy/postgres/`. No backup or raw test log was discarded.

Both runners delete only their newly created cluster, after `pg_ctl` confirms
shutdown and `postmaster.pid` is absent. An unverified shutdown retains the
cluster and returns failure. Keep-cluster mode stops the server but retains data.
An externally killed runner may require manual cleanup after verifying shutdown.

Runner cleanup verification: [commands, outcomes and cleanup inventory](maintenance/postgres-runner-cleanup.json).
The Windows runner passed all six M2 packages; Bash passed governance via Git Bash.
Both returned nonzero for an intentionally invalid Go test filter and still
removed their stopped cluster. This does not establish native Linux or race coverage.

Historical change inventories retain filenames as they existed during their
execution. The former root M1/M2 reports now live at the report links above;
original inventories are not rewritten as new verification results.
