-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/identity/projects.sql
-- Milestone: M2
-- Owner: M2-T01
--
-- Purpose / responsibilities:
-- Define tenant-scoped project persistence queries.
--
-- Boundaries / invariants:
-- No cross-tenant parent references.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test foreign keys and missing tenant scope.
--
-- Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
-- Task prerequisites: M0-T04
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: GetProject :one
SELECT tenant_id,id,name,active,created_at FROM identity.projects WHERE tenant_id=$1 AND id=$2;
-- name: ListProjects :many
SELECT tenant_id,id,name,active,created_at FROM identity.projects
WHERE tenant_id=$1 AND (sqlc.narg(project_id)::uuid IS NULL OR id=sqlc.narg(project_id)::uuid) ORDER BY created_at,id LIMIT 100;
-- name: CreateProject :one
INSERT INTO identity.projects(tenant_id,id,name) VALUES($1,$2,$3) RETURNING tenant_id,id,name,active,created_at;
-- name: UpdateProject :one
UPDATE identity.projects SET name=$3,active=$4 WHERE tenant_id=$1 AND id=$2 RETURNING tenant_id,id,name,active,created_at;
