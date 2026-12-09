-- name: ListProjects :many
SELECT id::text,code,name,department_id::text,owner_id::text,support_group_id::text,environment,version,archived FROM projects
WHERE (sqlc.arg(all_scope)::boolean OR department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_project_access(sqlc.arg(actor)::uuid,id) ORDER BY name,id LIMIT 500;
-- name: FindProject :one
SELECT id::text,code,name,department_id::text,owner_id::text,support_group_id::text,environment,version,archived FROM projects WHERE id=$1;
-- name: InsertProject :exec
INSERT INTO projects(id,code,name,department_id,owner_id,support_group_id,environment) VALUES($1,$2,$3,$4,$5,$6,$7);
-- name: UpdateProject :one
UPDATE projects SET name=$2,owner_id=$3,support_group_id=$4,environment=$5,archived=$6,version=version+1 WHERE id=$1 AND version=$7 RETURNING version;
-- name: DeleteProject :exec
DELETE FROM projects WHERE id=$1;
-- name: ProjectAssetCount :one
SELECT (SELECT count(*) FROM assets WHERE project_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM requests WHERE project_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM cloud_accounts WHERE project_id=sqlc.arg(id)::uuid);
-- name: ListAuditEvents :many
SELECT id::text,COALESCE(actor_id::text,'')::text AS actor_id,action,COALESCE(object_id::text,'')::text AS object_id,request_id,created_at FROM audit_events
ORDER BY created_at DESC,id LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);
-- name: CountAuditEvents :one
SELECT count(*) FROM audit_events;
