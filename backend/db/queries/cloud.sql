-- name: ListCloudAccounts :many
SELECT a.id::text AS id,a.code,a.name,a.credential_reference,a.department_id::text AS department_id,a.project_id::text AS project_id,a.region,a.environment,a.enabled,a.version,COALESCE(c.access_key_id,'')::text AS access_key_id,(c.account_id IS NOT NULL)::boolean AS has_access_key FROM cloud_accounts a LEFT JOIN cloud_account_credentials c ON c.account_id=a.id
WHERE (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_project_access(sqlc.arg(actor)::uuid,a.project_id) ORDER BY a.name LIMIT 100;
-- name: FindCloudAccount :one
SELECT a.id::text AS id,a.code,a.name,a.credential_reference,a.department_id::text AS department_id,a.project_id::text AS project_id,a.region,a.environment,a.enabled,a.version,COALESCE(c.access_key_id,'')::text AS access_key_id,(c.account_id IS NOT NULL)::boolean AS has_access_key FROM cloud_accounts a LEFT JOIN cloud_account_credentials c ON c.account_id=a.id WHERE a.id=$1;
-- name: InsertCloudAccount :exec
INSERT INTO cloud_accounts(id,code,name,credential_reference,department_id,project_id,region,environment,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);
-- name: UpdateCloudAccount :exec
UPDATE cloud_accounts SET name=$2,credential_reference=$3,enabled=$4,version=version+1 WHERE id=$1;
-- name: InsertCloudJob :exec
INSERT INTO cloud_sync_jobs(id,account_id,type_code,actor_id,account_snapshot) VALUES($1,$2,$3,$4,$5);
-- name: ListCloudJobs :many
SELECT j.id::text AS id,j.account_id::text AS account_id,a.name,COALESCE(s.name,'')::text AS schedule_name,j.type_code,j.status,j.page,j.attempts,j.error_code,j.version,j.created_at,j.finished_at
FROM cloud_sync_jobs j JOIN cloud_accounts a ON a.id=j.account_id LEFT JOIN cloud_sync_schedules s ON s.id=j.schedule_id WHERE (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_project_access(sqlc.arg(actor)::uuid,a.project_id) ORDER BY j.created_at DESC,j.id LIMIT 100;
-- name: FindCloudJob :one
SELECT id::text,account_id::text,type_code,actor_id::text,account_snapshot,status,page,attempts,fencing_token,lease_until,run_after,error_code,version,created_at,finished_at FROM cloud_sync_jobs WHERE id=$1 FOR UPDATE;
-- name: ClaimCloudJob :one
UPDATE cloud_sync_jobs SET status='RUNNING',attempts=attempts+1,fencing_token=fencing_token+1,lease_until=now()+interval '90 seconds',version=version+1
WHERE id=(SELECT id FROM cloud_sync_jobs WHERE ((status='QUEUED' AND run_after<=now()) OR (status='RUNNING' AND lease_until<now())) AND attempts<5 ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING id::text,account_id::text,type_code,actor_id::text,account_snapshot,status,page,attempts,fencing_token,version;
-- name: CheckCloudLease :one
SELECT id::text FROM cloud_sync_jobs WHERE id=sqlc.arg(id)::uuid AND status='RUNNING' AND fencing_token=sqlc.arg(token) AND lease_until>now() FOR UPDATE;
-- name: InsertCloudObservation :exec
INSERT INTO cloud_observations(job_id,external_id,name,attributes) VALUES($1,$2,$3,$4);
-- name: CountCloudObservations :one
SELECT count(*) FROM cloud_observations WHERE job_id=$1;
-- name: AdvanceCloudJob :exec
UPDATE cloud_sync_jobs SET status='QUEUED',page=page+1,attempts=0,lease_until=NULL,run_after=now()+interval '2 seconds',version=version+1 WHERE id=$1;
-- name: PreviewCloudJob :exec
UPDATE cloud_sync_jobs SET status='PREVIEW',lease_until=NULL,finished_at=now(),version=version+1 WHERE id=$1;
-- name: FailCloudJob :exec
UPDATE cloud_sync_jobs SET status=CASE WHEN attempts>=5 OR sqlc.arg(permanent)::boolean THEN 'FAILED' ELSE 'QUEUED' END,
error_code=sqlc.arg(error_code),lease_until=NULL,run_after=now()+interval '30 seconds',version=version+1 WHERE id=sqlc.arg(id)::uuid;
-- name: ExpireCloudJobs :exec
UPDATE cloud_sync_jobs SET status='FAILED',error_code='lease_exhausted',version=version+1 WHERE status='RUNNING' AND lease_until<now() AND attempts>=5;
-- name: SetCloudJobState :exec
UPDATE cloud_sync_jobs SET status=$2,version=version+1 WHERE id=$1;
-- name: ListCloudObservations :many
SELECT external_id,name,attributes FROM cloud_observations WHERE job_id=$1 ORDER BY external_id;
-- name: FindExternalResource :one
SELECT asset_id::text,missing_rounds,last_seen_at FROM external_resource_identities WHERE account_id=$1 AND type_code=$2 AND external_id=$3;
-- name: InsertExternalResource :exec
INSERT INTO external_resource_identities(account_id,type_code,external_id,asset_id) VALUES($1,$2,$3,$4);
-- name: UpdateCloudMissingRounds :exec
UPDATE external_resource_identities SET missing_rounds=CASE WHEN external_id IN(SELECT external_id FROM cloud_observations WHERE job_id=sqlc.arg(job_id)::uuid) THEN 0 ELSE missing_rounds+1 END,
last_seen_at=CASE WHEN external_id IN(SELECT external_id FROM cloud_observations WHERE job_id=sqlc.arg(job_id)::uuid) THEN now() ELSE last_seen_at END
WHERE account_id=sqlc.arg(account_id)::uuid AND type_code=sqlc.arg(type_code);
-- name: ListMissingCloudResources :many
SELECT e.asset_id::text AS asset_id,a.name,e.external_id,e.type_code,e.missing_rounds,e.last_seen_at FROM external_resource_identities e JOIN assets a ON a.id=e.asset_id
WHERE e.account_id=sqlc.arg(account_id)::uuid AND e.missing_rounds>0 ORDER BY e.missing_rounds DESC LIMIT 500;
-- name: InsertCloudDiff :exec
INSERT INTO cloud_sync_diffs(id,job_id,external_id,asset_id,expected_version,name,attributes,action)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(job_id)::uuid,sqlc.arg(external_id),NULLIF(sqlc.arg(asset_id)::text,'')::uuid,sqlc.arg(expected_version),sqlc.arg(name),sqlc.arg(attributes),sqlc.arg(action));
-- name: ListCloudDiffs :many
SELECT id::text,external_id,COALESCE(asset_id::text,'')::text AS asset_id,expected_version,name,attributes,action,state FROM cloud_sync_diffs WHERE job_id=sqlc.arg(job_id)::uuid ORDER BY external_id LIMIT 100 OFFSET sqlc.arg(page_offset);
-- name: FindCloudDiff :one
SELECT id::text,job_id::text,external_id,COALESCE(asset_id::text,'')::text AS asset_id,expected_version,name,attributes,action,state FROM cloud_sync_diffs WHERE id=$1;
-- name: CountPendingCloudDiffs :one
SELECT count(*) FROM cloud_sync_diffs WHERE job_id=$1 AND state='PENDING';
-- name: SetCloudDiffApplied :exec
UPDATE cloud_sync_diffs SET state='APPLIED' WHERE id=$1;

-- name: SaveCloudCredentials :exec
INSERT INTO cloud_account_credentials(account_id,access_key_id,secret_ciphertext) VALUES($1,$2,$3)
ON CONFLICT(account_id) DO UPDATE SET access_key_id=EXCLUDED.access_key_id,secret_ciphertext=EXCLUDED.secret_ciphertext,updated_at=now();
-- name: FindCloudCredentials :one
SELECT access_key_id,secret_ciphertext FROM cloud_account_credentials WHERE account_id=$1;
