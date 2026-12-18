-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/catalog/endpoints.sql
-- Milestone: M2
-- Owner: M2-T02
--
-- Purpose / responsibilities:
-- Define registered endpoint and model-version resolution queries.
--
-- Boundaries / invariants:
-- No secret exposure or caller-provided URL substitution.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test scoped lookup and historical identity.
--
-- Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
-- Task prerequisites: M1-T01, M2-T01
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: CreateEndpoint :one
INSERT INTO catalog.endpoints(tenant_id,id,provider_id,model_id,version_id,credential_id,base_url,policy_id,region,capacity_domain,capabilities,usage_reporting) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING *;
-- name: GetEndpoint :one
SELECT * FROM catalog.endpoints WHERE tenant_id=$1 AND id=$2;
-- name: SetEndpointActive :one
UPDATE catalog.endpoints SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;
-- name: ListEndpoint :many
SELECT e.* FROM catalog.endpoints e JOIN catalog.models m ON m.tenant_id=e.tenant_id AND m.id=e.model_id
WHERE e.tenant_id=$1 AND e.id>sqlc.arg(after_id)::uuid
AND (sqlc.narg(project_id)::uuid IS NULL OR m.project_id IS NULL OR m.project_id=sqlc.narg(project_id)::uuid) ORDER BY e.id LIMIT 100;
