-- FILE SPECIFICATION — L2 STANDARD
-- Path: queries/identity/tenants.sql
-- Milestone: M2
-- Owner: M2-T01
--
-- Purpose / responsibilities:
-- Define scoped tenant reads and lifecycle mutations.
--
-- Boundaries / invariants:
-- No broad access from missing authorization context.
--
-- Dependency boundary:
-- Owning schema migration, scoped transaction and sqlc contract; no unapproved cross-domain SQL.
--
-- Verification expectations:
-- Test ownership and isolation.
--
-- Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
-- Task prerequisites: M0-T04
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- name: LockTenant :one
SELECT id,name,active,revocation_epoch,created_at FROM identity.tenants WHERE id=$1 FOR UPDATE;
-- name: GetTenant :one
SELECT id,name,active,revocation_epoch,created_at FROM identity.tenants WHERE id=$1;
-- name: CreateTenant :one
INSERT INTO identity.tenants(id,name) VALUES($1,$2) RETURNING id,name,active,revocation_epoch,created_at;
-- name: UpdateTenant :one
UPDATE identity.tenants SET name=$2,active=$3 WHERE id=$1 RETURNING id,name,active,revocation_epoch,created_at;
