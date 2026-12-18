-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/identity/api_keys.sql
-- Milestone: M2
-- Owner: M2-T01
--
-- Purpose / responsibilities:
-- Define scoped key verifier, rotation and revocation queries.
--
-- Boundaries / invariants:
-- No plaintext key storage or unscoped tenant mutation.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test revocation, RLS and concurrent rotation.
--
-- Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
-- Task prerequisites: M0-T04
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: GetKey :one
SELECT id,tenant_id,project_id,scopes,created_at,expires_at,revoked_at FROM identity.api_keys WHERE tenant_id=$1 AND id=$2;
-- name: ListKeys :many
SELECT id,tenant_id,project_id,scopes,created_at,expires_at,revoked_at FROM identity.api_keys
WHERE tenant_id=$1 AND (sqlc.narg(project_id)::uuid IS NULL OR project_id=sqlc.narg(project_id)::uuid) ORDER BY created_at,id LIMIT 100;
-- name: CreateKey :one
INSERT INTO identity.api_keys(id,tenant_id,project_id,verifier,scopes,expires_at)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING id,tenant_id,project_id,scopes,created_at,expires_at,revoked_at;
-- name: RevokeKey :one
UPDATE identity.api_keys SET revoked_at=COALESCE(revoked_at,clock_timestamp())
WHERE tenant_id=$1 AND id=$2 RETURNING id,tenant_id,project_id,scopes,created_at,expires_at,revoked_at;
-- name: MarkCommitted :exec
INSERT INTO identity.mutation_commits(tenant_id,operation_id,action,resource_id) VALUES($1,$2,$3,$4);
-- name: ReadCommit :one
SELECT action,resource_id FROM identity.mutation_commits WHERE tenant_id=$1 AND operation_id=$2;
