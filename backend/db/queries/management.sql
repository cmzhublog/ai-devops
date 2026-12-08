-- name: FindManagedUser :one
SELECT u.id::text AS id,u.username,u.display_name,u.department_id::text AS department_id,d.name AS department_name,u.active,u.version,u.identity_source
FROM users u JOIN departments d ON d.id=u.department_id WHERE u.id=sqlc.arg(id)::uuid AND u.deleted_at IS NULL;

-- name: UpdateManagedUser :one
UPDATE users SET display_name=sqlc.arg(display_name),department_id=sqlc.arg(department_id)::uuid,active=sqlc.arg(active),
password_hash=CASE WHEN sqlc.arg(password_hash)::text='' THEN password_hash ELSE sqlc.arg(password_hash)::text END,
version=version+1,auth_version=auth_version+1
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND deleted_at IS NULL RETURNING version;

-- name: SoftDeleteUser :one
UPDATE users SET deleted_at=now(),active=false,version=version+1,auth_version=auth_version+1
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND deleted_at IS NULL RETURNING version;

-- name: RevokeUserSessions :exec
DELETE FROM sessions WHERE user_id=sqlc.arg(id)::uuid;

-- name: InvalidateUser :exec
UPDATE users SET auth_version=auth_version+1 WHERE id=sqlc.arg(id)::uuid;

-- name: FindManagedDepartment :one
SELECT id::text,name,COALESCE(parent_id::text,'')::text AS parent_id,version FROM departments WHERE id=sqlc.arg(id)::uuid AND deleted_at IS NULL;

-- name: UpdateManagedDepartment :one
UPDATE departments SET name=sqlc.arg(name),parent_id=NULLIF(sqlc.arg(parent_id)::text,'')::uuid,version=version+1
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND deleted_at IS NULL RETURNING version;

-- name: ResetDepartmentClosure :exec
DELETE FROM department_closure;

-- name: RebuildDepartmentClosure :exec
WITH RECURSIVE tree AS (
 SELECT id AS ancestor_id,id AS descendant_id,0 AS depth FROM departments
 UNION ALL SELECT t.ancestor_id,d.id,t.depth+1 FROM tree t JOIN departments d ON d.parent_id=t.descendant_id
) INSERT INTO department_closure SELECT ancestor_id,descendant_id,depth FROM tree;

-- name: DepartmentReferenceCount :one
SELECT (SELECT count(*) FROM departments WHERE parent_id=sqlc.arg(id)::uuid AND deleted_at IS NULL)
+(SELECT count(*) FROM users WHERE department_id=sqlc.arg(id)::uuid AND deleted_at IS NULL)
+(SELECT count(*) FROM role_bindings WHERE department_id=sqlc.arg(id)::uuid OR subject_department_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM assets WHERE department_id=sqlc.arg(id)::uuid AND deleted_at IS NULL)
+(SELECT count(*) FROM projects WHERE department_id=sqlc.arg(id)::uuid)
+(SELECT count(*) FROM asset_groups WHERE department_id=sqlc.arg(id)::uuid)
+(SELECT count(*) FROM ip_addresses WHERE department_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM requests WHERE department_id=sqlc.arg(id)::uuid)
+(SELECT count(*) FROM workflow_template_versions WHERE department_id=sqlc.arg(id)::uuid)+(SELECT count(*) FROM cloud_accounts WHERE department_id=sqlc.arg(id)::uuid) AS count;

-- name: SoftDeleteDepartment :one
UPDATE departments SET deleted_at=now(),version=version+1 WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND deleted_at IS NULL RETURNING version;

-- name: FindRole :one
SELECT id::text,code,name,builtin,version FROM roles WHERE id=sqlc.arg(id)::uuid;

-- name: RolePermissions :many
SELECT permission FROM role_permissions WHERE role_id=sqlc.arg(id)::uuid ORDER BY permission;

-- name: InsertRole :exec
INSERT INTO roles(id,code,name) VALUES(sqlc.arg(id)::uuid,sqlc.arg(code),sqlc.arg(name));

-- name: UpdateRole :one
UPDATE roles SET name=sqlc.arg(name),version=version+1 WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) AND NOT builtin RETURNING version;

-- name: ClearRolePermissions :exec
DELETE FROM role_permissions WHERE role_id=sqlc.arg(id)::uuid;

-- name: AddRolePermission :exec
INSERT INTO role_permissions(role_id,permission) VALUES(sqlc.arg(id)::uuid,sqlc.arg(permission));

-- name: RoleBindingCount :one
SELECT count(*) FROM role_bindings WHERE role_id=sqlc.arg(id)::uuid;

-- name: DeleteRole :exec
DELETE FROM roles WHERE id=sqlc.arg(id)::uuid AND NOT builtin;

-- name: ListGroups :many
SELECT g.id::text AS id,g.code,g.name,g.version,COALESCE(array_agg(m.user_id::text ORDER BY m.user_id) FILTER(WHERE u.deleted_at IS NULL AND m.user_id IS NOT NULL),'{}')::text[] AS member_ids
FROM user_groups g LEFT JOIN group_members m ON m.group_id=g.id LEFT JOIN users u ON u.id=m.user_id GROUP BY g.id ORDER BY g.name,g.id;

-- name: FindGroup :one
SELECT id::text,code,name,version FROM user_groups WHERE id=sqlc.arg(id)::uuid;

-- name: GroupMembers :many
SELECT user_id::text FROM group_members WHERE group_id=sqlc.arg(id)::uuid;

-- name: InsertGroup :exec
INSERT INTO user_groups(id,code,name) VALUES(sqlc.arg(id)::uuid,sqlc.arg(code),sqlc.arg(name));

-- name: UpdateGroup :one
UPDATE user_groups SET name=sqlc.arg(name),version=version+1 WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) RETURNING version;

-- name: ClearGroupMembers :exec
DELETE FROM group_members WHERE group_id=sqlc.arg(id)::uuid;

-- name: AddGroupMember :exec
INSERT INTO group_members(group_id,user_id) VALUES(sqlc.arg(id)::uuid,sqlc.arg(user_id)::uuid);

-- name: GroupBindingCount :one
SELECT count(*) FROM role_bindings WHERE group_id=sqlc.arg(id)::uuid;

-- name: DeleteGroup :exec
DELETE FROM user_groups WHERE id=sqlc.arg(id)::uuid;

-- name: ListManagementBindings :many
SELECT b.id::text AS id,b.role_id::text AS role_id,r.name AS role_name,
 CASE WHEN b.user_id IS NOT NULL THEN 'user' WHEN b.group_id IS NOT NULL THEN 'group' ELSE 'department' END::text AS subject_type,
 COALESCE(b.user_id,b.group_id,b.subject_department_id)::text AS subject_id,
 COALESCE(u.display_name,g.name,sd.name,'')::text AS subject_name,
 b.scope_kind,COALESCE(b.department_id::text,'')::text AS department_id,COALESCE(d.name,'')::text AS department_name,b.expires_at,b.version
FROM role_bindings b JOIN roles r ON r.id=b.role_id LEFT JOIN users u ON u.id=b.user_id
LEFT JOIN user_groups g ON g.id=b.group_id LEFT JOIN departments sd ON sd.id=b.subject_department_id
LEFT JOIN departments d ON d.id=b.department_id ORDER BY r.name,b.id;

-- name: InsertManagementBinding :exec
INSERT INTO role_bindings(id,role_id,user_id,group_id,subject_department_id,scope_kind,department_id,expires_at)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(role_id)::uuid,
 CASE WHEN sqlc.arg(subject_type)::text='user' THEN sqlc.arg(subject_id)::uuid END,
 CASE WHEN sqlc.arg(subject_type)::text='group' THEN sqlc.arg(subject_id)::uuid END,
 CASE WHEN sqlc.arg(subject_type)::text='department' THEN sqlc.arg(subject_id)::uuid END,
 sqlc.arg(scope_kind),NULLIF(sqlc.arg(department_id)::text,'')::uuid,sqlc.narg(expires_at));

-- name: DeleteManagementBinding :exec
DELETE FROM role_bindings WHERE id=sqlc.arg(id)::uuid;

-- name: UpdateManagementBinding :one
UPDATE role_bindings SET role_id=sqlc.arg(role_id)::uuid,
 user_id=CASE WHEN sqlc.arg(subject_type)::text='user' THEN sqlc.arg(subject_id)::uuid END,
 group_id=CASE WHEN sqlc.arg(subject_type)::text='group' THEN sqlc.arg(subject_id)::uuid END,
 subject_department_id=CASE WHEN sqlc.arg(subject_type)::text='department' THEN sqlc.arg(subject_id)::uuid END,
 scope_kind=sqlc.arg(scope_kind),department_id=NULLIF(sqlc.arg(department_id)::text,'')::uuid,expires_at=sqlc.narg(expires_at),version=version+1
WHERE id=sqlc.arg(id)::uuid AND version=sqlc.arg(version) RETURNING version;

-- name: EffectiveRoleUsers :many
SELECT DISTINCT u.id::text FROM users u JOIN role_bindings b ON
 (b.user_id=u.id OR b.subject_department_id=u.department_id OR b.group_id IN(SELECT group_id FROM group_members WHERE user_id=u.id))
WHERE b.role_id=sqlc.arg(id)::uuid;

-- name: CountActiveAdministrators :one
SELECT count(DISTINCT u.id) FROM users u JOIN role_bindings b ON
 (b.user_id=u.id OR b.subject_department_id=u.department_id OR b.group_id IN(SELECT group_id FROM group_members WHERE user_id=u.id))
JOIN roles r ON r.id=b.role_id
WHERE u.active AND u.deleted_at IS NULL AND u.identity_source='local' AND r.code='platform_admin' AND r.builtin AND b.scope_kind='all' AND b.expires_at IS NULL;

-- name: LockIdentityManagement :exec
SELECT pg_advisory_xact_lock(41800729);
