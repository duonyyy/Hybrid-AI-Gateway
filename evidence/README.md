<!-- L2 metadata: FILE_MANIFEST.json; verification status: TRACEABILITY_MATRIX.json. -->

# Evidence

## Project, model navigation, Policy summary and setup overview — 2026-12-22

[Report and missing APIs](frontend/20261222T144502Z/REPORT.md), [commands](frontend/20261222T144502Z/commands.json),
[change inventory](frontend/20261222T144502Z/changes.json), [runtime shutdown](frontend/20261222T144502Z/runtime.json).
Project details, model/version/endpoint/pricing navigation, complete Policy summary and scoped setup status implemented.
Lint/typecheck, 23 unit tests, build, 10 Chromium tests and Go M2 contract tests passed.
Native gateway/PostgreSQL and 390/768/1440px layouts verified. Controlled HTTP fixtures are identified separately.
Missing APIs and partial list limits are visible in the UI and report. Docker and independent review remain unverified.

## Policy workflow, resource names and API key form — 2026-12-22

[Report](frontend/20261222T143041Z/REPORT.md), [commands](frontend/20261222T143041Z/commands.json),
[change inventory](frontend/20261222T143041Z/changes.json), [runtime shutdown](frontend/20261222T143041Z/runtime.json).
Implemented the three user-approved UI priorities. Lint/typecheck, 21 unit tests, build and 8 Chromium tests passed.
Native gateway/PostgreSQL verified the wizard, resource relationships and key scopes/expiry payload.
Policy and API key layouts checked at 390/768/1440px. Docker and independent review remain unverified.
Backend acceptance and production inference gates are unchanged.

## Console M2 wording and task flows — 2026-12-22

[Scoped report](frontend/20261222T093131Z/REPORT.md), [commands](frontend/20261222T093131Z/commands.json),
[source/test inventory](frontend/20261222T093131Z/source-files.json), [runtime shutdown](frontend/20261222T093131Z/runtime.json).
Product-ui-language applied to connection, catalog selection, policy preview/publication, key confirmations and error recovery.
Lint/typecheck, 19 unit tests, build and 8 Chromium tests passed. Native gateway/PostgreSQL proof and controlled HTTP fixtures are identified separately.
Docker rebuild and independent review remain unverified. Production inference gates are unchanged.

## Docker M2 production build — 2026-12-21

[Docker report](docker/REPORT.md), [real browser/database verification](docker/20261221T143741Z/result.json),
[commands](docker/20261221T143741Z/commands.json), [runtime hardening](docker/20261221T143741Z/hardening.json).
Default Compose now runs static Nginx console, gateway and persistent PostgreSQL; native session stopped.
Docker E2E, volume persistence, 17 unit tests and fixture regression passed. Full production acceptance and inference gates remain unchanged.

## Local M2 console — 2026-12-20

[Frontend report](frontend/REPORT.md), [commands/exit status](frontend/20261220T120128Z/commands.json),
[runtime shutdown](frontend/20261220T120128Z/runtime.json) and [file inventory](frontend/20261220T120128Z/changes.json).
UI-01–UI-06 local scope passed npm ci/lint/typecheck, 17 unit tests, build and 8 Chromium browser tests.
Real native PostgreSQL/gateway lifecycle and outage/recovery are distinguished from controlled HTTP failure fixtures.
This does not close M0–M2 formal acceptance or enable production inference. Earlier frontend failure runs are retained.

## Current M0-M2 acceptance run — 2026-12-20

[Full report](m0-m2/20261220/REPORT.md), [all 23 requirement mappings](m0-m2/20261220/requirements.json),
[commands and exit status](m0-m2/20261220/commands.json), [source hashes](m0-m2/20261220/source-hashes.json),
and [change inventory](m0-m2/20261220/changes.json).
Milestones remain **BLOCKED for formal acceptance** pending independent review,
contract/acceptance sign-off and hosted CI of the working patch. See the report
for the verified runtime scope and remaining gates. The sections below and the
original M1/M2 report bodies are historical results, including their old environment blockers.

Current milestone pointers: [M0](m0/REPORT.md), [M1](m1/REPORT.md), [M2](m2/REPORT.md).

## Historical verification index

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
