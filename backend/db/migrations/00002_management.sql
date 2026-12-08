-- +goose Up
ALTER TABLE users ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN deleted_at timestamptz;
ALTER TABLE departments ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE departments ADD COLUMN deleted_at timestamptz;
ALTER TABLE roles ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE roles ADD COLUMN builtin boolean NOT NULL DEFAULT false;
UPDATE roles SET builtin=true WHERE code='platform_admin';
CREATE TABLE user_groups (
    id uuid PRIMARY KEY,
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-zA-Z0-9_.-]{3,64}$'),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    version integer NOT NULL DEFAULT 1
);
CREATE TABLE group_members (
    group_id uuid NOT NULL REFERENCES user_groups(id),
    user_id uuid NOT NULL REFERENCES users(id),
    PRIMARY KEY(group_id,user_id)
);
ALTER TABLE role_bindings ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE role_bindings ADD COLUMN group_id uuid REFERENCES user_groups(id);
ALTER TABLE role_bindings ADD COLUMN subject_department_id uuid REFERENCES departments(id);
ALTER TABLE role_bindings ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE role_bindings ADD CONSTRAINT single_subject CHECK (num_nonnulls(user_id,group_id,subject_department_id)=1);
CREATE UNIQUE INDEX binding_user_unique ON role_bindings(user_id,role_id,scope_kind,(COALESCE(department_id,'00000000-0000-0000-0000-000000000000'::uuid))) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX binding_group_unique ON role_bindings(group_id,role_id,scope_kind,(COALESCE(department_id,'00000000-0000-0000-0000-000000000000'::uuid))) WHERE group_id IS NOT NULL;
CREATE UNIQUE INDEX binding_department_unique ON role_bindings(subject_department_id,role_id,scope_kind,(COALESCE(department_id,'00000000-0000-0000-0000-000000000000'::uuid))) WHERE subject_department_id IS NOT NULL;
INSERT INTO role_permissions(role_id,permission)
SELECT id,permission FROM roles CROSS JOIN unnest(ARRAY[
 'iam.user.update','iam.user.delete','iam.department.update','iam.department.delete',
 'iam.role.create','iam.role.update','iam.role.delete','iam.permission.read',
 'iam.binding.read','iam.binding.create','iam.binding.update','iam.binding.delete',
 'iam.group.read','iam.group.create','iam.group.update','iam.group.delete'
]) AS permission WHERE code='platform_admin' ON CONFLICT DO NOTHING;

-- +goose Down
DROP INDEX binding_user_unique,binding_group_unique,binding_department_unique;
DELETE FROM role_bindings WHERE user_id IS NULL;
ALTER TABLE role_bindings DROP CONSTRAINT single_subject;
ALTER TABLE role_bindings DROP COLUMN version, DROP COLUMN group_id, DROP COLUMN subject_department_id;
ALTER TABLE role_bindings ALTER COLUMN user_id SET NOT NULL;
DROP TABLE group_members,user_groups;
ALTER TABLE roles DROP COLUMN version, DROP COLUMN builtin;
ALTER TABLE departments DROP COLUMN version, DROP COLUMN deleted_at;
ALTER TABLE users DROP COLUMN version, DROP COLUMN deleted_at;
