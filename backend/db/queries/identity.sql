-- name: FindLogin :one
SELECT id::text, username, display_name, department_id::text, password_hash, active, auth_version
FROM users WHERE username = $1 AND deleted_at IS NULL;

-- name: FindSession :one
SELECT u.id::text AS id, u.username, u.display_name, u.department_id::text AS department_id, s.csrf_token
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active AND u.deleted_at IS NULL AND s.auth_version = u.auth_version;

-- name: InsertSession :exec
INSERT INTO sessions(token_hash, user_id, csrf_token, auth_version, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(user_id)::uuid, sqlc.arg(csrf_token), sqlc.arg(auth_version), sqlc.arg(expires_at));

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: ListBindings :many
SELECT r.code, rp.permission, b.scope_kind, COALESCE(b.department_id::text, '')::text AS department_id
FROM role_bindings b JOIN roles r ON r.id = b.role_id
JOIN role_permissions rp ON rp.role_id = r.id
JOIN users principal ON principal.id = sqlc.arg(user_id)::uuid
WHERE (b.user_id=principal.id OR b.group_id IN (SELECT group_id FROM group_members WHERE user_id=principal.id) OR b.subject_department_id=principal.department_id) AND principal.active AND principal.deleted_at IS NULL AND (b.expires_at IS NULL OR b.expires_at > now());

-- name: ExpandDepartment :many
SELECT c.descendant_id::text FROM department_closure c JOIN departments d ON d.id=c.descendant_id WHERE c.ancestor_id = $1::uuid AND d.deleted_at IS NULL;

-- name: ListDepartments :many
SELECT id::text, name, COALESCE(parent_id::text, '')::text AS parent_id, version
FROM departments WHERE deleted_at IS NULL AND (sqlc.arg(all_departments)::boolean OR id::text = ANY(sqlc.arg(department_ids)::text[]))
ORDER BY name, id;

-- name: ListUsers :many
SELECT u.id::text AS id, u.username, u.display_name, u.department_id::text AS department_id, d.name AS department_name, u.active, u.version, u.identity_source
FROM users u JOIN departments d ON d.id = u.department_id
WHERE u.deleted_at IS NULL AND (sqlc.arg(all_departments)::boolean OR u.department_id::text = ANY(sqlc.arg(department_ids)::text[]))
AND (sqlc.arg(search)::text='' OR u.username ILIKE '%'||sqlc.arg(search)::text||'%' OR u.display_name ILIKE '%'||sqlc.arg(search)::text||'%')
AND (sqlc.arg(filter_department)::text='' OR u.department_id=NULLIF(sqlc.arg(filter_department)::text,'')::uuid)
AND (NOT sqlc.arg(active_only)::boolean OR u.active)
ORDER BY u.created_at, u.id LIMIT $1 OFFSET $2;

-- name: CountUsers :one
SELECT count(*) FROM users WHERE deleted_at IS NULL AND (sqlc.arg(all_departments)::boolean OR department_id::text = ANY(sqlc.arg(department_ids)::text[]))
AND (sqlc.arg(search)::text='' OR username ILIKE '%'||sqlc.arg(search)::text||'%' OR display_name ILIKE '%'||sqlc.arg(search)::text||'%')
AND (sqlc.arg(filter_department)::text='' OR department_id=NULLIF(sqlc.arg(filter_department)::text,'')::uuid)
AND (NOT sqlc.arg(active_only)::boolean OR active);

-- name: InsertDepartment :exec
INSERT INTO departments(id, name, parent_id) VALUES(sqlc.arg(id)::uuid, sqlc.arg(name), NULLIF(sqlc.arg(parent_id)::text, '')::uuid);

-- name: InsertDepartmentClosure :exec
INSERT INTO department_closure(ancestor_id, descendant_id, depth)
SELECT ancestor_id, sqlc.arg(id)::uuid, depth + 1 FROM department_closure WHERE descendant_id = NULLIF(sqlc.arg(parent_id)::text, '')::uuid
UNION ALL SELECT sqlc.arg(id)::uuid, sqlc.arg(id)::uuid, 0;

-- name: InsertUser :exec
INSERT INTO users(id, username, display_name, department_id, password_hash)
VALUES(sqlc.arg(id)::uuid, sqlc.arg(username), sqlc.arg(display_name), sqlc.arg(department_id)::uuid, sqlc.arg(password_hash));

-- name: RecordAudit :exec
INSERT INTO audit_events(id, actor_id, action, object_id, request_id) VALUES(sqlc.arg(id)::uuid, sqlc.arg(actor_id)::uuid, sqlc.arg(action), sqlc.arg(object_id)::uuid, sqlc.arg(request_id));

-- name: TakeRateLimit :one
INSERT INTO rate_limits(key_hash, attempts, reset_at) VALUES($1, 1, now() + interval '1 minute')
ON CONFLICT(key_hash) DO UPDATE SET attempts = CASE WHEN rate_limits.reset_at <= now() THEN 1 ELSE rate_limits.attempts + 1 END,
reset_at = CASE WHEN rate_limits.reset_at <= now() THEN now() + interval '1 minute' ELSE rate_limits.reset_at END
RETURNING attempts;

-- name: ListRoles :many
SELECT r.id::text AS id, r.code, r.name, r.version, r.builtin, COALESCE(array_agg(rp.permission ORDER BY rp.permission) FILTER (WHERE rp.permission IS NOT NULL), '{}')::text[] AS permissions
FROM roles r LEFT JOIN role_permissions rp ON rp.role_id = r.id GROUP BY r.id ORDER BY r.code;

-- name: CountUsersTotal :one
SELECT count(*) FROM users;

-- name: PruneExpiredSessions :exec
DELETE FROM sessions WHERE expires_at < now();

-- name: PruneExpiredLimits :exec
DELETE FROM rate_limits WHERE reset_at < now() - interval '1 hour';
-- name: FindUserSource :one
SELECT identity_source,COALESCE(directory_subject,'')::text AS directory_subject FROM users WHERE id=sqlc.arg(id)::uuid AND deleted_at IS NULL;
-- name: SetUserDirectorySource :exec
UPDATE users SET identity_source='ldap',directory_subject=NULLIF(sqlc.arg(subject)::text,'') WHERE id=sqlc.arg(id)::uuid;
