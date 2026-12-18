
-- name: CreatePolicy :one
INSERT INTO routing.policies(tenant_id,id,project_id,name) VALUES($1,$2,$3,$4) RETURNING *;
-- name: GetPolicy :one
SELECT * FROM routing.policies WHERE tenant_id=$1 AND id=$2;
-- name: CreatePolicyVersion :one
INSERT INTO routing.policy_versions(tenant_id,policy_id,id,ordinal,spec,digest) VALUES($1,$2,$3,$4,$5,$6) RETURNING *;
-- name: GetPolicyVersion :one
SELECT * FROM routing.policy_versions WHERE tenant_id=$1 AND policy_id=$2 AND id=$3;
-- name: UpdatePolicy :one
UPDATE routing.policies SET revision=revision+1,active_version_id=$3,published_at=$4,revocation_epoch=$5 WHERE tenant_id=$1 AND id=$2 AND revision=$6 RETURNING *;
-- name: DeletePolicyAliases :exec
DELETE FROM routing.aliases WHERE tenant_id=$1 AND policy_id=$2;
-- name: CreatePolicyAlias :exec
INSERT INTO routing.aliases(tenant_id,name,policy_id,version_id) VALUES($1,$2,$3,$4);
-- name: ListPolicyAliases :many
SELECT a.* FROM routing.aliases a JOIN routing.policies p ON p.tenant_id=a.tenant_id AND p.id=a.policy_id AND p.active_version_id=a.version_id
WHERE a.tenant_id=$1 AND a.name>sqlc.arg(after_name)::text AND (sqlc.narg(project_id)::uuid IS NULL OR p.project_id IS NULL OR p.project_id=sqlc.narg(project_id)::uuid)
ORDER BY a.name LIMIT 100;
-- name: GetPolicyAlias :one
SELECT * FROM routing.aliases WHERE tenant_id=$1 AND name=$2;
-- name: InsertPolicyTarget :exec
INSERT INTO routing.policy_targets(tenant_id,policy_id,version_id,endpoint_id,provider_id,model_id,model_version_id,pricing_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8);
