-- +goose Up
ALTER TABLE assets ADD COLUMN source_project_id uuid REFERENCES projects(id);
UPDATE assets a SET source_project_id=c.project_id FROM external_resource_identities e JOIN cloud_accounts c ON c.id=e.account_id WHERE e.asset_id=a.id AND a.source='cloud' AND a.project_id=c.project_id AND a.department_id=c.department_id AND a.environment=c.environment;
ALTER TABLE assets ADD COLUMN owner_id uuid REFERENCES users(id);
ALTER TABLE assets ADD CONSTRAINT asset_ownership CHECK (owner_id IS NULL OR project_id IS NULL);
ALTER TABLE requests ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE requests ADD COLUMN application_scope text NOT NULL DEFAULT 'project' CHECK(application_scope IN ('project','personal'));
ALTER TABLE requests ADD CONSTRAINT request_ownership CHECK ((application_scope='project')=(project_id IS NOT NULL));
ALTER TABLE workflow_template_versions ADD COLUMN application_scope text NOT NULL DEFAULT 'project' CHECK(application_scope IN ('project','personal'));
CREATE TABLE resource_grants (
 id uuid PRIMARY KEY,
 project_id uuid REFERENCES projects(id),
 asset_id uuid REFERENCES assets(id),
 user_id uuid REFERENCES users(id),
 group_id uuid REFERENCES user_groups(id),
 expires_at timestamptz,
 created_by uuid NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(num_nonnulls(project_id,asset_id)=1),
 CHECK(num_nonnulls(user_id,group_id)=1),
 UNIQUE NULLS NOT DISTINCT(project_id,asset_id,user_id,group_id)
);
CREATE INDEX resource_grants_user_idx ON resource_grants(user_id);
CREATE INDEX resource_grants_group_idx ON resource_grants(group_id);
INSERT INTO role_permissions(role_id,permission) SELECT id,'resource.access.manage' FROM roles WHERE code='platform_admin' ON CONFLICT DO NOTHING;

-- +goose StatementBegin
CREATE FUNCTION ops_has_permission(actor uuid, action text, department uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM role_bindings b JOIN role_permissions p ON p.role_id=b.role_id JOIN users u ON u.id=actor
 WHERE u.active AND u.deleted_at IS NULL AND p.permission=action AND (b.expires_at IS NULL OR b.expires_at>now())
 AND (b.user_id=actor OR b.subject_department_id=u.department_id OR EXISTS(SELECT 1 FROM group_members m WHERE m.group_id=b.group_id AND m.user_id=actor))
 AND (b.scope_kind='all' OR (b.scope_kind='department' AND b.department_id=department) OR (b.scope_kind='department_tree' AND EXISTS(SELECT 1 FROM department_closure c WHERE c.ancestor_id=b.department_id AND c.descendant_id=department))));
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION ops_project_access(actor uuid, project uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM projects p WHERE p.id=project AND (
 ops_has_permission(actor,'resource.access.manage',p.department_id)
 OR EXISTS(SELECT 1 FROM resource_grants g WHERE g.project_id=p.id AND (g.expires_at IS NULL OR g.expires_at>now()) AND (g.user_id=actor OR EXISTS(SELECT 1 FROM group_members m WHERE m.group_id=g.group_id AND m.user_id=actor)))
 OR (ops_has_permission(actor,'request.fulfillment.execute',p.department_id) AND EXISTS(SELECT 1 FROM group_members m WHERE m.group_id=p.support_group_id AND m.user_id=actor))));
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION ops_request_access(actor uuid, request uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM requests r WHERE r.id=request AND (
 r.applicant_id=actor OR ops_has_permission(actor,'resource.access.manage',r.department_id)
 OR (r.application_scope='project' AND ops_project_access(actor,r.project_id))
 OR EXISTS(SELECT 1 FROM workflow_tasks t JOIN workflow_nodes n ON n.id=t.node_id JOIN workflow_instances i ON i.id=n.instance_id WHERE i.request_id=r.id AND t.assignee_id=actor)));
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION ops_asset_access(actor uuid, asset uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM assets a WHERE a.id=asset AND (
 ops_has_permission(actor,'resource.access.manage',a.department_id)
 OR EXISTS(SELECT 1 FROM request_asset_links l JOIN requests r ON r.id=l.request_id WHERE l.asset_id=a.id AND r.applicant_id=actor AND r.status='WAITING_ACCEPTANCE')
 OR (a.source_project_id IS NOT NULL AND ops_has_permission(actor,'cloud.sync.apply',a.department_id) AND ops_project_access(actor,a.source_project_id))
 OR a.owner_id=actor
 OR (a.owner_id IS NULL AND a.project_id IS NOT NULL AND ops_project_access(actor,a.project_id))
 OR (a.project_id IS NULL AND EXISTS(SELECT 1 FROM resource_grants g WHERE g.asset_id=a.id AND (g.expires_at IS NULL OR g.expires_at>now()) AND (g.user_id=actor OR EXISTS(SELECT 1 FROM group_members m WHERE m.group_id=g.group_id AND m.user_id=actor))))
 OR (ops_has_permission(actor,'request.fulfillment.execute',a.department_id) AND EXISTS(
 SELECT 1 FROM workflow_tasks t JOIN workflow_nodes n ON n.id=t.node_id JOIN workflow_instances i ON i.id=n.instance_id JOIN requests r ON r.id=i.request_id
 WHERE t.assignee_id=actor AND t.state IN('PENDING','CLAIMED') AND n.kind='execution' AND n.state='ACTIVE' AND r.active_instance_id=i.id AND r.department_id=a.department_id AND r.environment=a.environment
 AND ((a.owner_id IS NULL AND (a.project_id IS NULL OR (r.application_scope='project' AND a.project_id=r.project_id))) OR EXISTS(SELECT 1 FROM request_asset_links l WHERE l.request_id=r.id AND l.asset_id=a.id))))));
$$;
-- +goose StatementEnd

-- +goose Down
-- Deliberately refuse rollback while personal requests or ownership would be lost.
DROP FUNCTION ops_asset_access, ops_request_access, ops_project_access, ops_has_permission;
DROP TABLE resource_grants;
ALTER TABLE workflow_template_versions DROP COLUMN application_scope;
ALTER TABLE requests DROP CONSTRAINT request_ownership;
ALTER TABLE requests DROP COLUMN application_scope;
ALTER TABLE requests ALTER COLUMN project_id SET NOT NULL;
ALTER TABLE assets DROP CONSTRAINT asset_ownership;
ALTER TABLE assets DROP COLUMN owner_id;
ALTER TABLE assets DROP COLUMN source_project_id;
DELETE FROM role_permissions WHERE permission='resource.access.manage';
