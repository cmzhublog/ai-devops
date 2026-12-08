-- +goose Up
CREATE TABLE workflow_templates(id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,enabled boolean NOT NULL DEFAULT true);
CREATE TABLE workflow_template_versions(
 id uuid PRIMARY KEY,template_id uuid NOT NULL REFERENCES workflow_templates(id),version integer NOT NULL,
 request_kind text NOT NULL,department_id uuid REFERENCES departments(id),project_id uuid REFERENCES projects(id),environment text NOT NULL,
 priority integer NOT NULL,definition jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(template_id,version)
);
CREATE TABLE requests(
 id uuid PRIMARY KEY,code text NOT NULL UNIQUE,title text NOT NULL,kind text NOT NULL,project_id uuid NOT NULL REFERENCES projects(id),
 department_id uuid NOT NULL REFERENCES departments(id),applicant_id uuid NOT NULL REFERENCES users(id),environment text NOT NULL,
 form jsonb NOT NULL,status text NOT NULL DEFAULT 'DRAFT' CHECK(status IN('DRAFT','IN_APPROVAL','RETURNED','REJECTED','APPROVED','FULFILLING','WAITING_ACCEPTANCE','COMPLETED','CANCELLED','TERMINATION_PENDING','TERMINATED')),revision integer NOT NULL DEFAULT 1,version integer NOT NULL DEFAULT 1,
 active_instance_id uuid,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX requests_scope_idx ON requests(department_id,created_at,id);
CREATE TABLE workflow_instances(
 id uuid PRIMARY KEY,request_id uuid NOT NULL REFERENCES requests(id),template_version_id uuid NOT NULL REFERENCES workflow_template_versions(id),
 revision integer NOT NULL,snapshot jsonb NOT NULL,state text NOT NULL DEFAULT 'ACTIVE',node_index integer NOT NULL DEFAULT 0,
 activation integer NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(request_id,revision)
);
ALTER TABLE requests ADD CONSTRAINT requests_instance_fk FOREIGN KEY(active_instance_id) REFERENCES workflow_instances(id);
CREATE TABLE workflow_nodes(
 id uuid PRIMARY KEY,instance_id uuid NOT NULL REFERENCES workflow_instances(id),node_index integer NOT NULL,activation integer NOT NULL,
 name text NOT NULL,kind text NOT NULL,mode text NOT NULL,group_id uuid REFERENCES user_groups(id),state text NOT NULL DEFAULT 'ACTIVE',
 due_at timestamptz NOT NULL,remind_at timestamptz NOT NULL,UNIQUE(instance_id,activation)
);
CREATE TABLE workflow_tasks(
 id uuid PRIMARY KEY,node_id uuid NOT NULL REFERENCES workflow_nodes(id),assignee_id uuid NOT NULL REFERENCES users(id),
 state text NOT NULL DEFAULT 'PENDING' CHECK(state IN('PENDING','CLAIMED','COMPLETED','CANCELLED')),decision text NOT NULL DEFAULT '',comment text NOT NULL DEFAULT '',version integer NOT NULL DEFAULT 1,
 reassigned boolean NOT NULL DEFAULT false,decided_at timestamptz,UNIQUE(node_id,assignee_id)
);
CREATE TABLE request_deliveries(
 id uuid PRIMARY KEY,request_id uuid NOT NULL REFERENCES requests(id),instance_id uuid NOT NULL REFERENCES workflow_instances(id),
 node_id uuid NOT NULL REFERENCES workflow_nodes(id),executor_id uuid NOT NULL REFERENCES users(id),manifest jsonb NOT NULL,
 version integer NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(request_id,version)
);
CREATE TABLE request_asset_links(
 request_id uuid NOT NULL REFERENCES requests(id),asset_id uuid NOT NULL REFERENCES assets(id),PRIMARY KEY(request_id,asset_id)
);
CREATE TABLE workflow_events(
 id uuid PRIMARY KEY,request_id uuid NOT NULL REFERENCES requests(id),actor_id uuid NOT NULL REFERENCES users(id),operation text NOT NULL,comment text NOT NULL,decision text NOT NULL,task_id uuid REFERENCES workflow_tasks(id),previous_assignee_id uuid REFERENCES users(id),new_assignee_id uuid REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE workflow_commands(
 actor_id uuid NOT NULL REFERENCES users(id),request_id uuid NOT NULL REFERENCES requests(id),key uuid NOT NULL,
 digest text NOT NULL,result_version integer NOT NULL,PRIMARY KEY(actor_id,request_id,key)
);
CREATE TABLE outbox_events(
 id uuid PRIMARY KEY,user_id uuid NOT NULL REFERENCES users(id),object_id uuid NOT NULL,event_type text NOT NULL,
 message text NOT NULL,delivered_at timestamptz,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE notifications(
 id uuid PRIMARY KEY,event_id uuid NOT NULL UNIQUE REFERENCES outbox_events(id),user_id uuid NOT NULL REFERENCES users(id),object_id uuid NOT NULL,
 event_type text NOT NULL,message text NOT NULL,read_at timestamptz,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE workflow_reminders(node_id uuid NOT NULL REFERENCES workflow_nodes(id),scheduled_at timestamptz NOT NULL,PRIMARY KEY(node_id,scheduled_at));
INSERT INTO role_permissions(role_id,permission)
SELECT id,permission FROM roles CROSS JOIN unnest(ARRAY[
 'workflow.template.read','workflow.template.manage','request.read','request.create','request.update','request.submit','workflow.task.approve',
 'request.fulfillment.execute','request.delivery.accept','workflow.manage','notification.read'
]) permission WHERE code='platform_admin' ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE workflow_reminders,workflow_events,notifications,outbox_events,workflow_commands,request_asset_links,request_deliveries,workflow_tasks,workflow_nodes;
ALTER TABLE requests DROP CONSTRAINT requests_instance_fk;
DROP TABLE workflow_instances,requests,workflow_template_versions,workflow_templates;
