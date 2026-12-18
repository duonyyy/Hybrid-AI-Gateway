-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/catalog/pricing.sql
-- Milestone: M2
-- Owner: M2-T02
--
-- Purpose / responsibilities:
-- Define immutable pricing snapshot reads and publication queries.
--
-- Boundaries / invariants:
-- No overwrite of prices used by existing attempts.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test historical lookup and currency/unit constraints.
--
-- Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
-- Task prerequisites: M1-T01, M2-T01
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: CreatePricing :one
INSERT INTO catalog.pricing(tenant_id,id,model_id,version_id,version,currency,unit_tokens,input_micros,output_micros,cache_micros,reasoning_micros,effective_from) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING *;
-- name: GetPricing :one
SELECT * FROM catalog.pricing WHERE tenant_id=$1 AND id=$2;
-- name: SetPricingActive :one
UPDATE catalog.pricing SET active=$3 WHERE tenant_id=$1 AND id=$2 AND revision=$4 RETURNING *;
-- name: ListPricing :many
SELECT p.* FROM catalog.pricing p JOIN catalog.models m ON m.tenant_id=p.tenant_id AND m.id=p.model_id
WHERE p.tenant_id=$1 AND p.id>sqlc.arg(after_id)::uuid
AND (sqlc.narg(project_id)::uuid IS NULL OR m.project_id IS NULL OR m.project_id=sqlc.narg(project_id)::uuid) ORDER BY p.id LIMIT 100;
