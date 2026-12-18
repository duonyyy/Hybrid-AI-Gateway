-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/catalog/providers.sql
-- Milestone: M2
-- Owner: M2-T02
--
-- Purpose / responsibilities:
-- Define provider metadata and credential-reference queries.
--
-- Boundaries / invariants:
-- No plaintext secret values in query output.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test reference constraints and deactivation.
--
-- Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
-- Task prerequisites: M1-T01, M2-T01
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: CreateProvider :one
INSERT INTO catalog.providers(tenant_id,id,name,kind) VALUES($1,$2,$3,$4) RETURNING *;
-- name: GetProvider :one
SELECT * FROM catalog.providers WHERE tenant_id=$1 AND id=$2;
-- name: SetProviderActive :one
UPDATE catalog.providers SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;
-- name: ListProvider :many
SELECT * FROM catalog.providers WHERE tenant_id=$1 AND id>sqlc.arg(after_id)::uuid ORDER BY id LIMIT 100;

-- name: CreateCredential :one
INSERT INTO catalog.credential_refs(tenant_id,id,provider_id,reference) VALUES($1,$2,$3,$4) RETURNING *;
-- name: GetCredential :one
SELECT * FROM catalog.credential_refs WHERE tenant_id=$1 AND id=$2;
-- name: SetCredentialActive :one
UPDATE catalog.credential_refs SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;
-- name: ListCredential :many
SELECT * FROM catalog.credential_refs WHERE tenant_id=$1 AND id>sqlc.arg(after_id)::uuid ORDER BY id LIMIT 100;
