-- name: ListCloudSchedules :many
SELECT s.id::text AS id,s.name,s.account_id::text AS account_id,a.name AS account_name,a.department_id::text AS department_id,s.type_code,s.cron_expression,s.timezone,s.enabled,s.actor_id::text AS actor_id,u.username AS actor_name,s.next_run_at,s.version,r.triggered_at AS last_triggered_at,COALESCE(r.result,'')::text AS last_result
FROM cloud_sync_schedules s JOIN cloud_accounts a ON a.id=s.account_id JOIN users u ON u.id=s.actor_id
LEFT JOIN LATERAL (SELECT triggered_at,result FROM cloud_schedule_runs WHERE schedule_id=s.id ORDER BY triggered_at DESC,id LIMIT 1) r ON true
WHERE s.deleted_at IS NULL AND (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_project_access(sqlc.arg(actor)::uuid,a.project_id) ORDER BY s.created_at DESC,s.id LIMIT 500;
-- name: FindCloudSchedule :one
SELECT s.id::text AS id,s.name,s.account_id::text AS account_id,a.department_id::text AS department_id,s.type_code,s.cron_expression,s.timezone,s.enabled,s.actor_id::text AS actor_id,s.next_run_at,s.version,s.deleted_at
FROM cloud_sync_schedules s JOIN cloud_accounts a ON a.id=s.account_id WHERE s.id=$1;
-- name: CountCloudSchedules :one
SELECT count(*) FROM cloud_sync_schedules WHERE deleted_at IS NULL;
-- name: InsertCloudSchedule :exec
INSERT INTO cloud_sync_schedules(id,name,account_id,type_code,cron_expression,timezone,enabled,actor_id,next_run_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);
-- name: UpdateCloudSchedule :exec
UPDATE cloud_sync_schedules SET name=$2,cron_expression=$3,timezone=$4,enabled=$5,actor_id=$6,next_run_at=$7,version=version+1 WHERE id=$1;
-- name: DeleteCloudSchedule :exec
UPDATE cloud_sync_schedules SET enabled=false,deleted_at=now(),version=version+1 WHERE id=$1;
-- name: DueCloudSchedules :many
SELECT id::text,account_id::text,type_code,cron_expression,timezone,actor_id::text,next_run_at FROM cloud_sync_schedules WHERE enabled AND deleted_at IS NULL AND next_run_at<=sqlc.arg(due_at)::timestamptz ORDER BY next_run_at,id LIMIT 20;
-- name: AdvanceCloudSchedule :exec
UPDATE cloud_sync_schedules SET next_run_at=$2,enabled=$3 WHERE id=$1;
-- name: HasActiveCloudJob :one
SELECT EXISTS(SELECT 1 FROM cloud_sync_jobs WHERE account_id=$1 AND type_code=$2 AND status IN('QUEUED','RUNNING','PREVIEW'));
-- name: SetCloudJobSchedule :exec
UPDATE cloud_sync_jobs SET schedule_id=$2 WHERE id=$1;
-- name: InsertCloudScheduleRun :exec
INSERT INTO cloud_schedule_runs(id,schedule_id,scheduled_for,triggered_at,result,job_id)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(schedule_id)::uuid,sqlc.arg(scheduled_for),sqlc.arg(triggered_at),sqlc.arg(result),NULLIF(sqlc.arg(job_id)::text,'')::uuid);
-- name: ListCloudScheduleRuns :many
SELECT r.id::text AS id,r.scheduled_for,r.triggered_at,r.result,COALESCE(r.job_id::text,'')::text AS job_id,COALESCE(j.status,'')::text AS job_status
FROM cloud_schedule_runs r LEFT JOIN cloud_sync_jobs j ON j.id=r.job_id WHERE r.schedule_id=$1 ORDER BY r.triggered_at DESC,r.id LIMIT 100;
-- name: PruneCloudScheduleRuns :exec
DELETE FROM cloud_schedule_runs WHERE id IN(SELECT id FROM cloud_schedule_runs WHERE triggered_at<now()-interval '90 days' ORDER BY triggered_at LIMIT 1000);
