-- name: AgentNamespace :one
SELECT id::text FROM agent_namespace WHERE singleton;
-- name: AgentAsset :one
SELECT a.id::text AS id,a.name,a.department_id::text AS department_id,a.version,a.deleted_at,t.code AS type_code,
 COALESCE(c.id::text,'')::text AS cloud_account_id,COALESCE(c.region,'')::text AS region,COALESCE(e.external_id,'')::text AS external_id
FROM assets a JOIN asset_type_versions v ON v.id=a.type_version_id JOIN asset_types t ON t.id=v.type_id
LEFT JOIN external_resource_identities e ON e.asset_id=a.id AND a.source='cloud'
LEFT JOIN cloud_accounts c ON c.id=e.account_id AND c.department_id=a.department_id AND c.project_id=COALESCE(a.source_project_id,a.project_id) AND c.environment=a.environment
WHERE a.id=$1;
-- name: FindAssetAgent :one
SELECT id::text,asset_id::text,agent_id,installation_id::text,identity_epoch,source_kind,source_digest,status,hostname,platform,architecture,agent_version,version,last_seen,latest_sample,latest_collected_at FROM agents WHERE asset_id=$1;
-- name: ListAgents :many
SELECT g.id::text AS id,g.asset_id::text AS asset_id,g.agent_id,g.installation_id::text AS installation_id,g.identity_epoch,g.source_kind,g.source_digest,g.status,g.hostname,g.platform,g.architecture,g.agent_version,g.version,g.last_seen,g.latest_sample,g.latest_collected_at
FROM agents g JOIN assets a ON a.id=g.asset_id
WHERE a.deleted_at IS NULL AND (sqlc.arg(all_scope)::boolean OR a.department_id=ANY(sqlc.arg(departments)::uuid[])) AND ops_asset_access(sqlc.arg(actor)::uuid,a.id)
ORDER BY g.created_at DESC,g.id LIMIT 500;
-- name: CreateAgentEnrollment :exec
INSERT INTO agent_enrollments(id,asset_id,asset_version,token_hash,allow_rebind,actor_id,reason,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8);
-- name: AgentEnrollmentByToken :one
SELECT id::text,asset_id::text,asset_version,allow_rebind,actor_id::text,expires_at,consumed_at,COALESCE(request_id::text,'')::text AS request_id,COALESCE(csr_digest,'')::text AS csr_digest,response FROM agent_enrollments WHERE token_hash=$1 FOR UPDATE;
-- name: PendingAssetEnrollmentCount :one
SELECT count(*) FROM agent_enrollments WHERE asset_id=$1 AND consumed_at IS NULL AND expires_at>now();
-- name: ConsumeAgentEnrollment :exec
UPDATE agent_enrollments SET consumed_at=now(),request_id=sqlc.arg(request_id)::uuid,csr_digest=sqlc.arg(csr_digest),response=sqlc.arg(response) WHERE id=sqlc.arg(id)::uuid;
-- name: SaveRegisteredAgent :exec
INSERT INTO agents(id,asset_id,agent_id,installation_id,identity_epoch,source_kind,source_digest,status,hostname,platform,architecture,agent_version)
VALUES(sqlc.arg(id)::uuid,sqlc.arg(asset_id)::uuid,sqlc.arg(agent_id),sqlc.arg(installation_id)::uuid,sqlc.arg(identity_epoch),sqlc.arg(source_kind),sqlc.arg(source_digest),'PENDING',sqlc.arg(hostname),sqlc.arg(platform),sqlc.arg(architecture),sqlc.arg(agent_version))
ON CONFLICT(asset_id) DO UPDATE SET agent_id=excluded.agent_id,installation_id=excluded.installation_id,identity_epoch=excluded.identity_epoch,source_kind=excluded.source_kind,source_digest=excluded.source_digest,status='PENDING',hostname=excluded.hostname,platform=excluded.platform,architecture=excluded.architecture,agent_version=excluded.agent_version,version=agents.version+1,last_seen=NULL,latest_sample=NULL,latest_collected_at=NULL;
-- name: InsertAgentCredential :exec
INSERT INTO agent_credentials(serial,agent_pk,identity_epoch,fingerprint,certificate,request_id,expires_at) VALUES(sqlc.arg(serial),sqlc.arg(agent_pk)::uuid,sqlc.arg(identity_epoch),sqlc.arg(fingerprint),sqlc.arg(certificate),sqlc.arg(request_id)::uuid,sqlc.arg(expires_at));
-- name: FindAgentCredential :one
SELECT c.serial,c.agent_pk::text AS agent_pk,c.identity_epoch,c.fingerprint,c.certificate,c.expires_at,g.asset_id::text AS asset_id,g.agent_id,g.installation_id::text AS installation_id,g.status,g.identity_epoch AS current_epoch,a.deleted_at
FROM agent_credentials c JOIN agents g ON g.id=c.agent_pk JOIN assets a ON a.id=g.asset_id WHERE c.serial=$1;
-- name: FindAgentRenewal :one
SELECT certificate,expires_at FROM agent_credentials WHERE agent_pk=sqlc.arg(agent_pk)::uuid AND request_id=sqlc.arg(request_id)::uuid AND identity_epoch=sqlc.arg(identity_epoch);
-- name: SetAgentStatus :exec
UPDATE agents SET status=$2,version=version+1 WHERE id=$1;
-- name: AgentHeartbeat :exec
UPDATE agents SET last_seen=now(),hostname=$2,agent_version=$3 WHERE id=$1;
-- name: FindAgentTelemetrySession :one
SELECT last_sequence,last_digest FROM agent_telemetry_sessions WHERE agent_pk=sqlc.arg(agent_pk)::uuid AND boot_id=sqlc.arg(boot_id)::uuid;
-- name: SaveAgentTelemetrySession :exec
INSERT INTO agent_telemetry_sessions(agent_pk,boot_id,last_sequence,last_digest) VALUES(sqlc.arg(agent_pk)::uuid,sqlc.arg(boot_id)::uuid,sqlc.arg(sequence),sqlc.arg(digest))
ON CONFLICT(agent_pk,boot_id) DO UPDATE SET last_sequence=excluded.last_sequence,last_digest=excluded.last_digest,updated_at=now();
-- name: SetAgentLatestSample :exec
UPDATE agents SET latest_sample=$2,latest_collected_at=$3 WHERE id=$1 AND (latest_collected_at IS NULL OR latest_collected_at<$3);
-- name: PruneAgentTelemetrySessions :exec
DELETE FROM agent_telemetry_sessions WHERE agent_pk=sqlc.arg(id)::uuid AND boot_id NOT IN(SELECT boot_id FROM agent_telemetry_sessions WHERE agent_pk=sqlc.arg(id)::uuid ORDER BY updated_at DESC LIMIT 8);
-- name: PruneExpiredAgentEnrollments :exec
DELETE FROM agent_enrollments WHERE expires_at<now()-interval '1 day';
-- name: InsertAgentEvent :exec
INSERT INTO agent_events(id,agent_pk,actor_id,event_type,reason) VALUES(sqlc.arg(id)::uuid,sqlc.arg(agent_pk)::uuid,sqlc.arg(actor_id)::uuid,sqlc.arg(event_type),sqlc.arg(reason));
-- name: ClearAgentTelemetrySessions :exec
DELETE FROM agent_telemetry_sessions WHERE agent_pk::text=sqlc.arg(id)::text;
