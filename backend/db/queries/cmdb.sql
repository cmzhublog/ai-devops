-- name: ListAssetTypes :many
SELECT t.id::text AS id,t.code,t.name,t.active,v.id::text AS version_id,v.version,v.schema FROM asset_types t JOIN asset_type_versions v ON v.type_id=t.id ORDER BY t.name,v.version DESC;
-- name: FindAssetTypeVersion :one
SELECT t.id::text AS id,t.code,t.name,t.active,v.id::text AS version_id,v.version,v.schema FROM asset_types t JOIN asset_type_versions v ON v.type_id=t.id WHERE v.id=sqlc.arg(id)::uuid;
-- name: InsertAssetType :exec
INSERT INTO asset_types(id,code,name) VALUES($1,$2,$3);
-- name: InsertAssetTypeVersion :exec
INSERT INTO asset_type_versions(id,type_id,version,schema) VALUES($1,$2,$3,$4);
-- name: RetireAssetType :exec
UPDATE asset_types SET active=false WHERE id=$1;
-- name: AssetTypeUseCount :one
SELECT count(*) FROM assets a JOIN asset_type_versions v ON v.id=a.type_version_id WHERE v.type_id=$1 AND a.deleted_at IS NULL;
-- name: FindAsset :one
SELECT a.id::text AS id,a.code,a.name,a.type_version_id::text AS type_version_id,t.code AS type_code,t.name AS type_name,
 COALESCE(a.source_project_id::text,'')::text AS source_project_id,COALESCE(a.owner_id::text,'')::text AS owner_id,a.department_id::text AS department_id,COALESCE(a.project_id::text,'')::text AS project_id,a.environment,a.status,a.description,a.metadata,a.attributes,a.source,a.version,
 a.deleted_at,a.created_at,a.updated_at,a.updated_by::text AS updated_by,
 COALESCE(c.name,'')::text AS cloud_account_name,COALESCE(c.code,'')::text AS cloud_account_code
FROM assets a JOIN asset_type_versions v ON v.id=a.type_version_id JOIN asset_types t ON t.id=v.type_id
LEFT JOIN external_resource_identities e ON e.asset_id=a.id AND a.source='cloud'
LEFT JOIN cloud_accounts c ON c.id=e.account_id AND c.department_id=a.department_id AND c.project_id=COALESCE(a.source_project_id,a.project_id) AND c.environment=a.environment WHERE a.id=sqlc.arg(id)::uuid;
-- name: ListAssets :many
SELECT a.id::text AS id,a.code,a.name,a.type_version_id::text AS type_version_id,t.code AS type_code,t.name AS type_name,
 COALESCE(a.source_project_id::text,'')::text AS source_project_id,COALESCE(a.owner_id::text,'')::text AS owner_id,a.department_id::text AS department_id,COALESCE(a.project_id::text,'')::text AS project_id,a.environment,a.status,a.description,a.metadata,a.attributes,a.source,a.version,
 a.deleted_at,a.created_at,a.updated_at,a.updated_by::text AS updated_by,
 COALESCE(c.name,'')::text AS cloud_account_name,COALESCE(c.code,'')::text AS cloud_account_code
FROM assets a JOIN asset_type_versions v ON v.id=a.type_version_id JOIN asset_types t ON t.id=v.type_id
LEFT JOIN external_resource_identities e ON e.asset_id=a.id AND a.source='cloud'
LEFT JOIN cloud_accounts c ON c.id=e.account_id AND c.department_id=a.department_id AND c.project_id=COALESCE(a.source_project_id,a.project_id) AND c.environment=a.environment
WHERE (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[]))
AND ops_asset_access(sqlc.arg(actor)::uuid,a.id)
AND (sqlc.arg(filter_department)::text='' OR a.department_id=NULLIF(sqlc.arg(filter_department)::text,'')::uuid)
AND (sqlc.arg(environment)::text='' OR a.environment=sqlc.arg(environment))
AND (NOT sqlc.arg(delivery)::boolean OR (a.owner_id IS NULL AND (a.project_id IS NULL OR a.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid)))
AND (sqlc.arg(delivery)::boolean OR sqlc.arg(project_id)::text='' OR a.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid)
AND ((a.deleted_at IS NOT NULL)=sqlc.arg(deleted)::boolean)
AND (sqlc.arg(search)::text='' OR a.name ILIKE '%'||sqlc.arg(search)||'%' OR a.code ILIKE '%'||sqlc.arg(search)||'%')
AND (sqlc.arg(type_id)::text='' OR t.id=NULLIF(sqlc.arg(type_id)::text,'')::uuid)
ORDER BY a.created_at DESC,a.id LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);
-- name: CountAssets :one
SELECT count(*) FROM assets a JOIN asset_type_versions v ON v.id=a.type_version_id
WHERE (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[]))
AND ops_asset_access(sqlc.arg(actor)::uuid,a.id)
AND (sqlc.arg(filter_department)::text='' OR a.department_id=NULLIF(sqlc.arg(filter_department)::text,'')::uuid)
AND (sqlc.arg(environment)::text='' OR a.environment=sqlc.arg(environment))
AND (NOT sqlc.arg(delivery)::boolean OR (a.owner_id IS NULL AND (a.project_id IS NULL OR a.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid)))
AND (sqlc.arg(delivery)::boolean OR sqlc.arg(project_id)::text='' OR a.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid)
AND ((a.deleted_at IS NOT NULL)=sqlc.arg(deleted)::boolean)
AND (sqlc.arg(search)::text='' OR a.name ILIKE '%'||sqlc.arg(search)||'%' OR a.code ILIKE '%'||sqlc.arg(search)||'%')
AND (sqlc.arg(type_id)::text='' OR v.type_id=NULLIF(sqlc.arg(type_id)::text,'')::uuid);
-- name: InsertAsset :exec
INSERT INTO assets(id,code,name,type_version_id,department_id,project_id,environment,status,description,metadata,attributes,source,updated_by)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(code),sqlc.arg(name),sqlc.arg(type_version_id)::uuid,sqlc.arg(department_id)::uuid,NULLIF(sqlc.arg(project_id)::text,'')::uuid,
sqlc.arg(environment),sqlc.arg(status),sqlc.arg(description),sqlc.arg(metadata),sqlc.arg(attributes),sqlc.arg(source),sqlc.arg(actor)::uuid);
-- name: UpdateAsset :one
UPDATE assets SET name=sqlc.arg(name),type_version_id=sqlc.arg(type_version_id)::uuid,department_id=sqlc.arg(department_id)::uuid,project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid,
environment=sqlc.arg(environment),status=sqlc.arg(status),description=sqlc.arg(description),metadata=sqlc.arg(metadata),attributes=sqlc.arg(attributes),version=version+1,updated_at=now(),updated_by=sqlc.arg(actor)::uuid
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND deleted_at IS NULL RETURNING version;
-- name: SetAssetDeleted :one
UPDATE assets SET deleted_at=CASE WHEN sqlc.arg(deleted)::boolean THEN now() ELSE NULL END,version=version+1,updated_at=now(),updated_by=sqlc.arg(actor)::uuid
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND ((deleted_at IS NULL)=sqlc.arg(deleted)::boolean) RETURNING version;
-- name: RecordAssetRevision :exec
INSERT INTO asset_revisions(asset_id,version,snapshot,reason,actor_id) SELECT id,version,to_jsonb(a),sqlc.arg(reason),sqlc.arg(actor)::uuid FROM assets a WHERE id=sqlc.arg(id)::uuid;
-- name: ListAssetRevisions :many
SELECT version,snapshot,reason,actor_id::text AS actor_id,created_at FROM asset_revisions WHERE asset_id=$1 ORDER BY version DESC LIMIT 100;
-- name: ClearAssetUniqueValues :exec
DELETE FROM asset_unique_values WHERE asset_id=$1;
-- name: InsertAssetUniqueValue :exec
INSERT INTO asset_unique_values(type_id,field,value,asset_id) VALUES($1,$2,$3,$4);
-- name: AssetDependencyCount :one
SELECT (SELECT count(*) FROM asset_relations WHERE source_id=sqlc.arg(id)::uuid OR target_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM ip_addresses WHERE asset_id=sqlc.arg(id)::uuid)
+(SELECT count(*) FROM request_asset_links l JOIN requests r ON r.id=l.request_id WHERE l.asset_id=sqlc.arg(id)::uuid AND r.status NOT IN('COMPLETED','CANCELLED','REJECTED','TERMINATED'));
-- name: ListAssetGroups :many
SELECT g.id::text AS id,g.code,g.name,g.department_id::text AS department_id,g.version,
COALESCE(array_agg(m.asset_id::text ORDER BY m.asset_id) FILTER(WHERE m.asset_id IS NOT NULL),'{}')::text[] AS member_ids
FROM asset_groups g LEFT JOIN asset_group_members m ON m.group_id=g.id AND ops_asset_access(sqlc.arg(actor)::uuid,m.asset_id)
WHERE (sqlc.arg(all_scope)::boolean OR g.department_id=ANY(sqlc.arg(departments)::uuid[])) GROUP BY g.id HAVING count(m.asset_id)>0 OR ops_has_permission(sqlc.arg(actor)::uuid,'resource.access.manage',g.department_id) ORDER BY g.name;
-- name: FindAssetGroup :one
SELECT id::text,code,name,department_id::text,version FROM asset_groups WHERE id=$1;
-- name: InsertAssetGroup :exec
INSERT INTO asset_groups(id,code,name,department_id) VALUES($1,$2,$3,$4);
-- name: UpdateAssetGroup :one
UPDATE asset_groups SET name=$2,version=version+1 WHERE id=$1 AND version=$3 RETURNING version;
-- name: ClearAssetGroupMembers :exec
DELETE FROM asset_group_members WHERE group_id=$1;
-- name: AddAssetGroupMember :exec
INSERT INTO asset_group_members(group_id,asset_id) VALUES($1,$2);
-- name: DeleteAssetGroup :exec
DELETE FROM asset_groups WHERE id=$1;
-- name: ListRelationTypes :many
SELECT id::text,code,name,source_type_id::text,target_type_id::text,cardinality FROM asset_relation_types ORDER BY name;
-- name: InsertRelationType :exec
INSERT INTO asset_relation_types(id,code,name,source_type_id,target_type_id,cardinality) VALUES($1,$2,$3,$4,$5,$6);
-- name: FindRelationType :one
SELECT id::text,code,name,source_type_id::text,target_type_id::text,cardinality FROM asset_relation_types WHERE id=$1;
-- name: ListAssetRelations :many
SELECT r.id::text AS id,r.type_id::text AS type_id,t.name,r.source_id::text AS source_id,r.target_id::text AS target_id,s.name AS source_name,d.name AS target_name FROM asset_relations r
JOIN asset_relation_types t ON t.id=r.type_id JOIN assets s ON s.id=r.source_id JOIN assets d ON d.id=r.target_id
WHERE (r.source_id=sqlc.arg(id)::uuid OR r.target_id=sqlc.arg(id)::uuid)
AND (sqlc.arg(all_scope)::boolean OR (s.department_id=ANY(sqlc.arg(departments)::uuid[]) AND d.department_id=ANY(sqlc.arg(departments)::uuid[]))) AND ops_asset_access(sqlc.arg(actor)::uuid,s.id) AND ops_asset_access(sqlc.arg(actor)::uuid,d.id) ORDER BY r.id;
-- name: RelationCardinalityConflict :one
SELECT count(*) FROM asset_relations WHERE type_id=$1 AND (($2::text='one_to_one' AND (source_id=$3 OR target_id=$4)) OR ($2::text='one_to_many' AND target_id=$4));
-- name: InsertAssetRelation :exec
INSERT INTO asset_relations(id,type_id,source_id,target_id) VALUES($1,$2,$3,$4);
-- name: FindAssetRelation :one
SELECT id::text,type_id::text,source_id::text,target_id::text FROM asset_relations WHERE id=$1;
-- name: DeleteAssetRelation :exec
DELETE FROM asset_relations WHERE id=$1;
-- name: ListIPAddresses :many
SELECT id::text,network_space,host(address)::text AS address,department_id::text,COALESCE(asset_id::text,'')::text AS asset_id,purpose,version FROM ip_addresses
WHERE (sqlc.arg(all_scope)::boolean OR department_id=ANY(sqlc.arg(departments)::uuid[])) AND ((asset_id IS NOT NULL AND ops_asset_access(sqlc.arg(actor)::uuid,asset_id)) OR (asset_id IS NULL AND ops_has_permission(sqlc.arg(actor)::uuid,'resource.access.manage',department_id))) ORDER BY network_space,address LIMIT 500;
-- name: FindIPAddress :one
SELECT id::text,network_space,host(address)::text AS address,department_id::text,COALESCE(asset_id::text,'')::text AS asset_id,purpose,version FROM ip_addresses WHERE id=$1;
-- name: InsertIPAddress :exec
INSERT INTO ip_addresses(id,network_space,address,department_id,asset_id,purpose) VALUES(sqlc.arg(id)::uuid,sqlc.arg(network_space),sqlc.arg(address)::text::inet,sqlc.arg(department_id)::uuid,NULLIF(sqlc.arg(asset_id)::text,'')::uuid,sqlc.arg(purpose));
-- name: UpdateIPAddress :one
UPDATE ip_addresses SET asset_id=NULLIF(sqlc.arg(asset_id)::text,'')::uuid,purpose=sqlc.arg(purpose),version=version+1 WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) RETURNING version;
-- name: DeleteIPAddress :exec
DELETE FROM ip_addresses WHERE id=$1;
