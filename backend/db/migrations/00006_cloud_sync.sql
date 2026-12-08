-- +goose Up
CREATE TABLE cloud_accounts(
 id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,provider text NOT NULL DEFAULT 'aliyun' CHECK(provider='aliyun'),
 credential_reference text NOT NULL,department_id uuid NOT NULL REFERENCES departments(id),project_id uuid NOT NULL REFERENCES projects(id),
 region text NOT NULL,environment text NOT NULL,enabled boolean NOT NULL DEFAULT true,version integer NOT NULL DEFAULT 1
);
CREATE TABLE cloud_sync_jobs(
 id uuid PRIMARY KEY,account_id uuid NOT NULL REFERENCES cloud_accounts(id),type_code text NOT NULL CHECK(type_code IN('ecs','rds')),
 actor_id uuid NOT NULL REFERENCES users(id),account_snapshot jsonb NOT NULL,status text NOT NULL DEFAULT 'QUEUED' CHECK(status IN('QUEUED','RUNNING','PREVIEW','APPLIED','FAILED','CANCELLED')),
 page integer NOT NULL DEFAULT 1,attempts integer NOT NULL DEFAULT 0,fencing_token bigint NOT NULL DEFAULT 0,lease_until timestamptz,
 run_after timestamptz NOT NULL DEFAULT now(),error_code text NOT NULL DEFAULT '',version integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz
);
CREATE UNIQUE INDEX cloud_scope_active_job ON cloud_sync_jobs(account_id,type_code) WHERE status IN('QUEUED','RUNNING','PREVIEW');
CREATE TABLE cloud_observations(job_id uuid NOT NULL REFERENCES cloud_sync_jobs(id),external_id text NOT NULL,name text NOT NULL,attributes jsonb NOT NULL,PRIMARY KEY(job_id,external_id));
CREATE TABLE external_resource_identities(
 account_id uuid NOT NULL REFERENCES cloud_accounts(id),type_code text NOT NULL,external_id text NOT NULL,asset_id uuid NOT NULL UNIQUE REFERENCES assets(id),
 missing_rounds integer NOT NULL DEFAULT 0,last_seen_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(account_id,type_code,external_id)
);
CREATE TABLE cloud_sync_diffs(
 id uuid PRIMARY KEY,job_id uuid NOT NULL REFERENCES cloud_sync_jobs(id),external_id text NOT NULL,
 asset_id uuid REFERENCES assets(id),expected_version integer NOT NULL DEFAULT 0,name text NOT NULL,attributes jsonb NOT NULL,
 action text NOT NULL CHECK(action IN('CREATE','UPDATE')),state text NOT NULL DEFAULT 'PENDING' CHECK(state IN('PENDING','APPLIED')),UNIQUE(job_id,external_id)
);
INSERT INTO role_permissions(role_id,permission) SELECT id,permission FROM roles CROSS JOIN unnest(ARRAY['cloud.account.read','cloud.account.manage','cloud.sync.read','cloud.sync.run','cloud.sync.apply']) permission WHERE code='platform_admin' ON CONFLICT DO NOTHING;
-- +goose Down
DROP TABLE cloud_sync_diffs,external_resource_identities,cloud_observations,cloud_sync_jobs,cloud_accounts;
