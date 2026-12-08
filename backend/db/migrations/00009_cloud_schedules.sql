-- +goose Up
CREATE TABLE cloud_sync_schedules (
 id uuid PRIMARY KEY,
 name text NOT NULL CHECK(length(name) BETWEEN 1 AND 80),
 account_id uuid NOT NULL REFERENCES cloud_accounts(id),
 type_code text NOT NULL CHECK(type_code IN('ecs','rds')),
 cron_expression text NOT NULL,
 timezone text NOT NULL,
 enabled boolean NOT NULL,
 actor_id uuid NOT NULL REFERENCES users(id),
 next_run_at timestamptz NOT NULL,
 version integer NOT NULL DEFAULT 1,
 deleted_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX cloud_schedule_scope ON cloud_sync_schedules(account_id,type_code) WHERE deleted_at IS NULL;
CREATE INDEX cloud_schedule_due ON cloud_sync_schedules(next_run_at) WHERE enabled AND deleted_at IS NULL;
ALTER TABLE cloud_sync_jobs ADD COLUMN schedule_id uuid REFERENCES cloud_sync_schedules(id);
CREATE TABLE cloud_schedule_runs (
 id uuid PRIMARY KEY,
 schedule_id uuid NOT NULL REFERENCES cloud_sync_schedules(id),
 scheduled_for timestamptz NOT NULL,
 triggered_at timestamptz NOT NULL DEFAULT now(),
 result text NOT NULL CHECK(result IN('ENQUEUED','SKIPPED_BUSY','SKIPPED_ACCOUNT','SKIPPED_SCOPE','INVALID_SCHEDULE')),
 job_id uuid REFERENCES cloud_sync_jobs(id),
 UNIQUE(schedule_id,scheduled_for)
);
CREATE INDEX cloud_schedule_runs_recent ON cloud_schedule_runs(schedule_id,triggered_at DESC);
INSERT INTO role_permissions(role_id,permission) SELECT id,'cloud.schedule.manage' FROM roles WHERE code='platform_admin' ON CONFLICT DO NOTHING;
-- +goose Down
DELETE FROM role_permissions WHERE permission='cloud.schedule.manage';
DROP TABLE cloud_schedule_runs;
ALTER TABLE cloud_sync_jobs DROP COLUMN schedule_id;
DROP TABLE cloud_sync_schedules;
