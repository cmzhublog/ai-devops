-- name: CanAccessProject :one
SELECT ops_project_access(sqlc.arg(actor)::uuid,sqlc.arg(id)::uuid)::boolean;
-- name: CanAccessAsset :one
SELECT ops_asset_access(sqlc.arg(actor)::uuid,sqlc.arg(id)::uuid)::boolean;
-- name: CanAccessRequest :one
SELECT ops_request_access(sqlc.arg(actor)::uuid,sqlc.arg(id)::uuid)::boolean;
-- name: ListResourceGrants :many
SELECT g.id::text AS id,COALESCE(g.project_id::text,'')::text AS project_id,COALESCE(g.asset_id::text,'')::text AS asset_id,COALESCE(g.user_id::text,'')::text AS user_id,COALESCE(g.group_id::text,'')::text AS group_id,COALESCE(u.display_name,ug.name,'')::text AS subject_name,g.expires_at,g.created_at FROM resource_grants g LEFT JOIN users u ON u.id=g.user_id LEFT JOIN user_groups ug ON ug.id=g.group_id
WHERE g.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid OR g.asset_id=NULLIF(sqlc.arg(asset_id)::text,'')::uuid ORDER BY g.created_at,g.id LIMIT 500;
-- name: InsertResourceGrant :exec
INSERT INTO resource_grants(id,project_id,asset_id,user_id,group_id,expires_at,created_by) VALUES(sqlc.arg(id)::uuid,NULLIF(sqlc.arg(project_id)::text,'')::uuid,NULLIF(sqlc.arg(asset_id)::text,'')::uuid,NULLIF(sqlc.arg(user_id)::text,'')::uuid,NULLIF(sqlc.arg(group_id)::text,'')::uuid,sqlc.narg(expires_at)::timestamptz,sqlc.arg(actor)::uuid);
-- name: DeleteResourceGrant :execrows
DELETE FROM resource_grants WHERE id=sqlc.arg(id)::uuid AND (project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid OR asset_id=NULLIF(sqlc.arg(asset_id)::text,'')::uuid);
-- name: AssignDeliveredAsset :execrows
UPDATE assets SET project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid,owner_id=NULLIF(sqlc.arg(owner_id)::text,'')::uuid,version=version+1,updated_at=now(),updated_by=sqlc.arg(actor)::uuid
WHERE id=sqlc.arg(id)::uuid AND deleted_at IS NULL AND department_id=sqlc.arg(department_id)::uuid AND environment=sqlc.arg(environment)
AND owner_id IS NULL AND (project_id IS NULL OR project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid);

-- name: SetCloudSourceProject :exec
UPDATE assets SET source_project_id=sqlc.arg(project)::uuid WHERE id=sqlc.arg(id)::uuid AND source='cloud' AND source_project_id IS NULL;
-- name: ClearAssetGrants :exec
DELETE FROM resource_grants WHERE asset_id::text=sqlc.arg(id)::text;
-- name: AssetReservedByOtherRequest :one
SELECT EXISTS(SELECT 1 FROM request_asset_links l JOIN requests r ON r.id=l.request_id WHERE l.asset_id=sqlc.arg(asset)::uuid AND l.request_id<>sqlc.arg(request)::uuid AND r.status NOT IN('COMPLETED','CANCELLED','REJECTED','TERMINATED'));
-- name: ReleasePersonalAsset :execrows
UPDATE assets SET owner_id=NULL,version=version+1,updated_at=now(),updated_by=sqlc.arg(actor)::uuid WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND owner_id IS NOT NULL AND project_id IS NULL AND deleted_at IS NULL;
