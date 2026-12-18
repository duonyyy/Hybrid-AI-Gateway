-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/catalog/models.sql
-- Milestone: M2
-- Owner: M2-T02
--
-- Purpose / responsibilities:
-- Define model/version queries and authorized listing inputs.
--
-- Boundaries / invariants:
-- Do not silently include inactive or forbidden targets.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test version resolution and deactivation.
--
-- Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
-- Task prerequisites: M1-T01, M2-T01
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: CreateModel :one
INSERT INTO catalog.models(tenant_id,id,provider_id,project_id,name,capabilities,visible) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING *;
-- name: GetModel :one
SELECT * FROM catalog.models WHERE tenant_id=$1 AND id=$2;
-- name: SetModelActive :one
UPDATE catalog.models SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;

-- name: CreateVersion :one
INSERT INTO catalog.model_versions(tenant_id,id,provider_id,model_id,version,upstream_model,capabilities,usage_reporting) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;
-- name: GetVersion :one
SELECT * FROM catalog.model_versions WHERE tenant_id=$1 AND id=$2;
-- name: SetVersionActive :one
UPDATE catalog.model_versions SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;

-- name: ListModels :many
SELECT * FROM catalog.models WHERE tenant_id=$1 AND id>sqlc.arg(after_id)::uuid
AND (sqlc.narg(project_id)::uuid IS NULL OR project_id IS NULL OR project_id=sqlc.narg(project_id)::uuid)
ORDER BY id LIMIT 100;
-- name: ListVersions :many
SELECT * FROM catalog.model_versions WHERE tenant_id=$1 AND model_id=$2 AND id>sqlc.arg(after_id)::uuid ORDER BY id LIMIT 100;
-- name: SetModelVisibility :one
UPDATE catalog.models SET visible=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;
-- name: ListVisibleModels :many
SELECT m.* FROM catalog.models m JOIN catalog.providers p ON p.tenant_id=m.tenant_id AND p.id=m.provider_id
WHERE m.tenant_id=$1 AND m.id>sqlc.arg(after_id)::uuid AND m.active AND m.visible AND p.active
AND (sqlc.narg(project_id)::uuid IS NULL OR m.project_id IS NULL OR m.project_id=sqlc.narg(project_id)::uuid)
AND EXISTS(SELECT FROM catalog.model_versions v JOIN catalog.endpoints e ON e.tenant_id=v.tenant_id AND e.version_id=v.id
 LEFT JOIN catalog.credential_refs c ON c.tenant_id=e.tenant_id AND c.id=e.credential_id
 WHERE v.tenant_id=m.tenant_id AND v.model_id=m.id AND v.active AND e.active
 AND (e.credential_id IS NULL OR c.active))
ORDER BY m.id LIMIT 100;
