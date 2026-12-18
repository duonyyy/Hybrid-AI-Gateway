
-- name: InsertAuditEvent :exec
INSERT INTO audit.events(tenant_id,operation_id,actor_key_id,project_id,action,resource_id,previous_version,new_version,correlation_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);
-- name: ListAuditEvents :many
SELECT tenant_id,operation_id,actor_key_id,project_id,action,resource_id,previous_version,new_version,correlation_id,occurred_at,outcome FROM audit.events
WHERE tenant_id=$1 AND (sqlc.narg(project_id)::uuid IS NULL OR project_id=sqlc.narg(project_id)::uuid) AND operation_id>sqlc.arg(after_id)::uuid ORDER BY operation_id LIMIT 100;
