# Integration owner: the sole agent in the user-authorized M0-M2 acceptance run.
# Only scoped records are updated; excluded directories are never opened.
$ErrorActionPreference='Stop'
$matrix=Get-Content TRACEABILITY_MATRIX.json -Raw|ConvertFrom-Json
$mapping=@{
'M0-T01'=@{source=@('internal/config/config.go','cmd/gateway/main.go','internal/platform/httpserver/http.go','internal/platform/lifecycle/serve.go');tests=@('internal/config/config_test.go','internal/platform/httpserver/http_test.go','internal/platform/httpserver/upgrade_test.go','internal/platform/lifecycle/serve_test.go','internal/app/app_test.go')}
'M0-T02'=@{source=@('internal/platform/persistence/postgres.go','internal/platform/cache/redis.go','cmd/migrate/main.go','migrations/migrations.go','migrations/00001_foundation.sql','migrations/00002_app_schema_usage.sql');tests=@('tests/integration/dependencies_test.go','tests/integration/quickstart_test.go','internal/platform/cache/bounds_test.go','internal/platform/cache/redis_test.go','internal/identity/postgres_test.go')}
'M0-T03'=@{source=@('internal/app/app.go','internal/app/identity.go','internal/platform/observability/telemetry.go');tests=@('internal/app/app_test.go','internal/platform/observability/telemetry_test.go','evidence/m0-m2/20261220/runtime-check.ps1','tests/integration/quickstart_test.go')}
'M0-T04'=@{source=@('go.mod','go.sum','Dockerfile','compose.yaml','Makefile','.github/workflows/ci.yml','deploy/docker/init-roles.sh','deploy/docker/smoke.sh','README.md');tests=@('tests/integration/dependencies_test.go','tests/integration/quickstart_test.go','evidence/m0-m2/20261220/linux-checks.sh')}
'M1-T01'=@{source=@('internal/inference/contracts.go','internal/inference/validation.go','api/openapi/inference.yaml');tests=@('internal/inference/contracts_test.go','internal/inference/validation_test.go','tests/contract/inference/openapi_test.go','internal/streaming/commit_test.go')}
'M1-T02'=@{source=@('internal/provider/provider.go','internal/provider/openai/adapter.go','internal/provider/anthropic/adapter.go','internal/provider/gemini/adapter.go','internal/provider/compatible/adapter.go');tests=@('internal/provider/contracttest/fixtures.go','internal/provider/rich_contract_test.go','internal/provider/bounds_test.go','internal/provider/registry_test.go','internal/catalog/endpoint_security_test.go')}
'M1-T03'=@{source=@('internal/inference/handler.go','internal/inference/service.go','internal/streaming/sse.go','internal/streaming/commit.go','internal/app/fixture.go','internal/app/app.go');tests=@('internal/inference/handler_test.go','internal/inference/service_test.go','tests/contract/inference/api_test.go','tests/contract/inference/streaming_test.go','internal/app/app_test.go')}
'M2-T01'=@{source=@('internal/identity/store.go','internal/identity/keys.go','internal/identity/auth.go','internal/tenant/store.go','internal/tenant/context.go','internal/identity/handler.go','internal/tenant/handler.go','internal/app/identity.go','migrations/00200_identity.sql','queries/identity/');tests=@('internal/identity/postgres_test.go','internal/identity/commit_ack_test.go','internal/identity/runtime_test.go','internal/identity/keys_test.go','tests/integration/quickstart_test.go','tests/contract/admin/contract_test.go')}
'M2-T02'=@{source=@('internal/catalog/store.go','internal/catalog/store_queries.go','internal/catalog/service.go','internal/catalog/endpoint_security.go','internal/catalog/config.go','internal/catalog/handler.go','internal/app/identity.go','migrations/00210_catalog.sql','queries/catalog/','api/openapi/admin-m2.yaml');tests=@('internal/catalog/catalog_test.go','internal/catalog/endpoint_security_test.go','internal/catalog/runtime_test.go','internal/catalog/capability_storage_test.go','tests/contract/admin/contract_test.go')}
'M2-T03'=@{source=@('internal/governance/publication.go','internal/governance/authorize.go','internal/governance/store.go','internal/configuration/snapshot.go','internal/audit/store.go','internal/audit/event.go','internal/governance/handler.go','internal/app/identity.go','migrations/00220_routing_audit.sql','queries/routing/','api/openapi/admin-m2.yaml');tests=@('internal/governance/publication_test.go','internal/governance/commit_ack_test.go','internal/governance/version_compatibility_test.go','internal/configuration/snapshot_test.go','internal/audit/correlation_test.go','tests/contract/admin/contract_test.go')}
}
$notes=@{
'GW-M0-T01-R01'='Default disabled; invalid env rejected; only fixture/disabled accepted.'
'GW-M0-T01-R02'='Dual listeners; chunked body/header limits; server request IDs; pre/postcommit panic and flush/controller coverage.'
'GW-M0-T01-R03'='Bind collision, in-flight drain and forced deadline covered; real container SIGTERM is recorded separately.'
'GW-M0-T02-R01'='Restricted pools; SET LOCAL tenant state; rollback/reuse and role validation against real PostgreSQL.'
'GW-M0-T02-R02'='Fixed missing foundation embedding; full down to version zero and re-up; legacy M2-only database backfill via CLI.'
'GW-M0-T02-R03'='Fixed four mutation attempts, URL-overridden connection cap and disabled context deadline; real Valkey roundtrip/outage/startup rejection.'
'GW-M0-T03-R01'='Real probes healthy/outage/recovery and management isolation; production dispatch stays false.'
'GW-M0-T03-R02'='Captured logs/spans/metrics and redaction; app creates spans without exporting. Exporter is optional per requirement; injected exporter path tested in observability.New, no app exporter configuration claimed.'
'GW-M0-T04-R01'='Go security patch 1.26.12, lock verification, license inventory and Docker/Compose execution. govulncheck results are scoped to database at run time.'
'GW-M0-T04-R02'='CI action SHAs pinned from upstream refs; security step added; integration serialized. Local equivalent commands run; hosted Actions NOT_RUN without publishing.'
'GW-M0-T04-R03'='All 23 scoped requirement IDs mapped. Independent review and milestone acceptance remain open; no excluded file is a prerequisite.'
'GW-M1-T01-R01'='Canonical schema, unsupported fields, capabilities and unknown-vs-zero usage covered; contract freeze sign-off is not inferred from tests.'
'GW-M1-T01-R02'='Header/write/flush commitment and independent finish/usage/terminal contract fixtures.'
'GW-M1-T02-R01'='Seven adapter dialects use real controlled HTTP peers, rich tool/image/usage fixtures. No paid cloud validation required by acceptance text.'
'GW-M1-T02-R02'='SDK retry zero, non-replayable POST, redirect denial, upstream attempt counting and conservative dispatch certainty.'
'GW-M1-T03-R01'='Fragmented UTF-8/tools/usage and bounded stream parsing; actual slow socket/disconnect tests; synthetic embeddings only.'
'GW-M1-T03-R02'='Precommit JSON vs postcommit failure frame; no fake DONE; cancellation; fixture loopback only; production disabled.'
'GW-M2-T01-R01'='Exact scopes, project/tenant binding, issuance/expiry/delegation/rotation/revoke; secret response only; durable readback after lost ACK.'
'GW-M2-T01-R02'='FORCE RLS, composite FK, restricted ownership/membership, transaction-local context and audit rollback.'
'GW-M2-T02-R01'='Immutable versions/pricing/history; capability compatibility; revision conflicts; JSON redaction and M2-specific HTTP contract.'
'GW-M2-T02-R02'='Operator tenant/kind/URL binding, prohibited CIDRs, DNS re-resolution/pinning, TLS, redirects, proxy denial and immutable secret-resolver binding.'
'GW-M2-T03-R01'='Atomic immutable policy publication, concurrent writers/aliases, audit correlation and lost COMMIT ACK recovery; preserved historical digests.'
'GW-M2-T03-R02'='Authoritative snapshot/cache payload and freshness checks; revocation/principal/project binding; local-only/fallback/spending feasibility fail closed. No routing dispatch.'
}
$records=@()
foreach($r in $matrix.requirements|Where-Object milestone -in M0,M1,M2){
 $map=$mapping[$r.task]
 $records+=@{id=$r.id;behavior=$r.requirement;acceptance=$r.acceptance;source_and_callers=$map.source;tests=$map.tests;observation=$notes[$r.id];verification=@('VERIFIED_SOURCE');execution_evidence=@('verified-native/commands.json','verified/linux-integration-serial.log','verified/linux-race.log','runtime.json','commands.json');remaining_gate=if($r.id -like 'GW-M0-T04-R02'){'Hosted CI NOT_RUN; independent review open'}elseif($r.id -like 'GW-M0-T04-R03'){'Independent review and milestone acceptance open'}elseif($r.milestone -eq 'M1'){'Canonical contract freeze and predecessor acceptance sign-off open'}else{'Independent review and predecessor acceptance open'}}
}
$records|ConvertTo-Json -Depth 8|Set-Content (Join-Path $PSScriptRoot 'requirements.json')
