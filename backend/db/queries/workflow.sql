-- name: ListWorkflowTemplates :many
SELECT t.id::text AS id,t.code,t.name,t.enabled,v.id::text AS version_id,v.version,v.request_kind,v.application_scope,
 COALESCE(v.department_id::text,'')::text AS department_id,COALESCE(v.project_id::text,'')::text AS project_id,v.environment,v.priority,v.definition
FROM workflow_templates t JOIN workflow_template_versions v ON v.template_id=t.id ORDER BY t.name,v.version DESC;
-- name: InsertWorkflowTemplate :exec
INSERT INTO workflow_templates(id,code,name) VALUES($1,$2,$3);
-- name: SetWorkflowTemplateEnabled :exec
UPDATE workflow_templates SET enabled=$2 WHERE id=$1;
-- name: InsertWorkflowTemplateVersion :exec
INSERT INTO workflow_template_versions(id,template_id,version,request_kind,department_id,project_id,environment,priority,definition,application_scope)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(template_id)::uuid,sqlc.arg(version),sqlc.arg(request_kind),NULLIF(sqlc.arg(department_id)::text,'')::uuid,NULLIF(sqlc.arg(project_id)::text,'')::uuid,sqlc.arg(environment),sqlc.arg(priority),sqlc.arg(definition),sqlc.arg(application_scope));
-- name: MatchWorkflowTemplates :many
SELECT v.id::text AS id,v.definition,v.priority FROM workflow_template_versions v JOIN workflow_templates t ON t.id=v.template_id
WHERE t.enabled AND v.version=(SELECT max(v2.version) FROM workflow_template_versions v2 WHERE v2.template_id=t.id)
AND v.application_scope=sqlc.arg(application_scope) AND v.request_kind=sqlc.arg(kind) AND (v.department_id IS NULL OR v.department_id=sqlc.arg(department_id)::uuid)
AND (v.project_id IS NULL OR v.project_id=NULLIF(sqlc.arg(project_id)::text,'')::uuid) AND (v.environment='*' OR v.environment=sqlc.arg(environment))
ORDER BY v.priority DESC,v.id;
-- name: ListRequests :many
SELECT id::text,code,title,kind,application_scope,COALESCE(project_id::text,'')::text AS project_id,department_id::text,applicant_id::text,environment,form,status,revision,version,
 COALESCE(active_instance_id::text,'')::text AS active_instance_id,created_at,updated_at FROM requests
WHERE (sqlc.arg(all_scope)::boolean OR department_id=ANY(sqlc.arg(departments)::uuid[]))
AND ops_request_access(sqlc.arg(actor)::uuid,id) AND (sqlc.arg(mine)::boolean=false OR applicant_id=sqlc.arg(actor)::uuid)
ORDER BY created_at DESC,id LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);
-- name: CountRequests :one
SELECT count(*) FROM requests WHERE (sqlc.arg(all_scope)::boolean OR department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_request_access(sqlc.arg(actor)::uuid,id) AND (sqlc.arg(mine)::boolean=false OR applicant_id=sqlc.arg(actor)::uuid);
-- name: FindRequest :one
SELECT id::text,code,title,kind,application_scope,COALESCE(project_id::text,'')::text AS project_id,department_id::text,applicant_id::text,environment,form,status,revision,version,
 COALESCE(active_instance_id::text,'')::text AS active_instance_id,created_at,updated_at FROM requests WHERE id=$1;
-- name: LockRequest :exec
SELECT id FROM requests WHERE id=$1 FOR UPDATE;
-- name: InsertRequest :exec
INSERT INTO requests(id,code,title,kind,project_id,department_id,applicant_id,environment,form,application_scope) VALUES(sqlc.arg(id)::uuid,sqlc.arg(code),sqlc.arg(title),sqlc.arg(kind),NULLIF(sqlc.arg(project_id)::text,'')::uuid,sqlc.arg(department_id)::uuid,sqlc.arg(applicant_id)::uuid,sqlc.arg(environment),sqlc.arg(form),sqlc.arg(application_scope));
-- name: EditRequest :exec
UPDATE requests SET title=$2,form=$3,version=version+1,updated_at=now() WHERE id=$1;
-- name: SetRequestState :exec
UPDATE requests SET status=sqlc.arg(status),active_instance_id=NULLIF(sqlc.arg(instance_id)::text,'')::uuid,revision=sqlc.arg(revision),version=version+1,updated_at=now() WHERE id=sqlc.arg(id)::uuid;
-- name: InsertWorkflowInstance :exec
INSERT INTO workflow_instances(id,request_id,template_version_id,revision,snapshot) VALUES($1,$2,$3,$4,$5);
-- name: FindWorkflowInstance :one
SELECT id::text,request_id::text,template_version_id::text,revision,snapshot,state,node_index,activation FROM workflow_instances WHERE id=$1 FOR UPDATE;
-- name: SetWorkflowInstanceState :exec
UPDATE workflow_instances SET state=$2,node_index=$3,activation=$4 WHERE id=$1;
-- name: InsertWorkflowNode :exec
INSERT INTO workflow_nodes(id,instance_id,node_index,activation,name,kind,mode,group_id,state,due_at,remind_at)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(instance_id)::uuid,sqlc.arg(node_index),sqlc.arg(activation),sqlc.arg(name),sqlc.arg(kind),sqlc.arg(mode),NULLIF(sqlc.arg(group_id)::text,'')::uuid,sqlc.arg(state),sqlc.arg(due_at),sqlc.arg(due_at));
-- name: FindActiveWorkflowNode :one
SELECT id::text,instance_id::text,node_index,activation,name,kind,mode,COALESCE(group_id::text,'')::text AS group_id,state,due_at FROM workflow_nodes
WHERE instance_id=$1 AND state IN('ACTIVE','BLOCKED') ORDER BY activation DESC LIMIT 1;
-- name: SetWorkflowNodeState :exec
UPDATE workflow_nodes SET state=$2 WHERE id=$1;
-- name: InsertWorkflowTask :exec
INSERT INTO workflow_tasks(id,node_id,assignee_id,reassigned) VALUES($1,$2,$3,$4);
-- name: FindWorkflowTask :one
SELECT id::text,node_id::text,assignee_id::text,state,decision,comment,version,reassigned FROM workflow_tasks WHERE id=$1;
-- name: DecideWorkflowTask :exec
UPDATE workflow_tasks SET state=$2,decision=$3,comment=$4,version=version+1,decided_at=now() WHERE id=$1;
-- name: ReassignWorkflowTask :exec
UPDATE workflow_tasks SET assignee_id=$2,reassigned=true,version=version+1 WHERE id=$1;
-- name: CancelWorkflowTasks :exec
UPDATE workflow_tasks SET state='CANCELLED',version=version+1 WHERE node_id=sqlc.arg(node_id)::uuid AND state IN('PENDING','CLAIMED') AND id<>sqlc.arg(except_id)::uuid;
-- name: PendingApprovalCount :one
SELECT count(*) FROM workflow_tasks WHERE node_id=$1 AND state='PENDING';
-- name: PriorApprovers :many
SELECT DISTINCT t.assignee_id::text FROM workflow_tasks t JOIN workflow_nodes n ON n.id=t.node_id WHERE n.instance_id=$1 AND n.kind='approval' AND t.decision='approve';
-- name: InstanceExecutors :many
SELECT DISTINCT t.assignee_id::text FROM workflow_tasks t JOIN workflow_nodes n ON n.id=t.node_id WHERE n.instance_id=$1 AND n.kind='execution' AND t.state IN('CLAIMED','COMPLETED');
-- name: ListRequestTasks :many
SELECT t.id::text AS id,t.assignee_id::text AS assignee_id,u.display_name AS assignee_name,t.state,t.decision,t.comment,t.version,t.reassigned,
 n.id::text AS node_id,n.name,n.kind,n.mode,n.state AS node_state,n.activation,n.node_index,n.due_at,i.id::text AS instance_id,i.revision
FROM workflow_tasks t JOIN users u ON u.id=t.assignee_id JOIN workflow_nodes n ON n.id=t.node_id JOIN workflow_instances i ON i.id=n.instance_id WHERE i.request_id=$1 ORDER BY i.revision DESC,n.activation DESC,t.id LIMIT 1000;
-- name: ListBlockedNodes :many
SELECT n.id::text AS id,n.instance_id::text AS instance_id,n.name,n.kind,n.activation,n.node_index,n.due_at,i.revision FROM workflow_nodes n JOIN workflow_instances i ON i.id=n.instance_id WHERE i.request_id=$1 AND n.state='BLOCKED';
-- name: InsertDelivery :exec
INSERT INTO request_deliveries(id,request_id,instance_id,node_id,executor_id,manifest,version) VALUES($1,$2,$3,$4,$5,$6,$7);
-- name: ListDeliveries :many
SELECT id::text,executor_id::text,manifest,version,created_at FROM request_deliveries WHERE request_id=$1 ORDER BY version DESC;
-- name: LinkRequestAsset :exec
INSERT INTO request_asset_links(request_id,asset_id) VALUES($1,$2) ON CONFLICT DO NOTHING;
-- name: FindWorkflowCommand :one
SELECT digest,result_version FROM workflow_commands WHERE actor_id=$1 AND request_id=$2 AND key=$3;
-- name: InsertWorkflowCommand :exec
INSERT INTO workflow_commands(actor_id,request_id,key,digest,result_version) VALUES($1,$2,$3,$4,$5);
-- name: InsertOutboxEvent :exec
INSERT INTO outbox_events(id,user_id,object_id,event_type,message) VALUES($1,$2,$3,$4,$5);
-- name: ListNotifications :many
SELECT id::text,object_id::text,event_type,message,read_at,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC,id LIMIT 100;
-- name: ReadNotification :exec
UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE id=sqlc.arg(id)::uuid AND user_id=sqlc.arg(user_id)::uuid;
-- name: FindDueWorkflowNodes :many
SELECT n.id::text AS id,n.instance_id::text AS instance_id,n.remind_at FROM workflow_nodes n JOIN workflow_instances i ON i.id=n.instance_id JOIN requests r ON r.active_instance_id=i.id
WHERE n.state IN('ACTIVE','BLOCKED') AND n.remind_at<=now() AND r.status NOT IN('TERMINATION_PENDING') ORDER BY n.remind_at FOR UPDATE OF n SKIP LOCKED LIMIT 50;
-- name: InsertWorkflowReminder :exec
INSERT INTO workflow_reminders(node_id,scheduled_at) VALUES($1,$2) ON CONFLICT DO NOTHING;
-- name: AdvanceWorkflowReminder :exec
UPDATE workflow_nodes SET remind_at=now()+interval '6 hours' WHERE id=$1;
-- name: PendingNodeAssignees :many
SELECT assignee_id::text FROM workflow_tasks WHERE node_id=$1 AND state IN('PENDING','CLAIMED');
-- name: ClaimNotificationEvents :many
SELECT id::text,user_id::text,object_id::text,event_type,message FROM outbox_events WHERE delivered_at IS NULL ORDER BY created_at,id FOR UPDATE SKIP LOCKED LIMIT 100;
-- name: InsertNotification :exec
INSERT INTO notifications(id,event_id,user_id,object_id,event_type,message) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(event_id) DO NOTHING;
-- name: MarkOutboxDelivered :exec
UPDATE outbox_events SET delivered_at=now() WHERE id=$1;
-- name: InsertWorkflowEvent :exec
INSERT INTO workflow_events(id,request_id,actor_id,operation,comment,decision,task_id,previous_assignee_id,new_assignee_id)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(request_id)::uuid,sqlc.arg(actor_id)::uuid,sqlc.arg(operation),sqlc.arg(comment),sqlc.arg(decision),NULLIF(sqlc.arg(task_id)::text,'')::uuid,NULLIF(sqlc.arg(previous_assignee_id)::text,'')::uuid,NULLIF(sqlc.arg(new_assignee_id)::text,'')::uuid);
-- name: ListWorkflowEvents :many
SELECT id::text,actor_id::text,operation,comment,decision,COALESCE(task_id::text,'')::text AS task_id,COALESCE(previous_assignee_id::text,'')::text AS previous_assignee_id,COALESCE(new_assignee_id::text,'')::text AS new_assignee_id,created_at
FROM workflow_events WHERE request_id=$1 ORDER BY created_at DESC,id LIMIT 1000;
