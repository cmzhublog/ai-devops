-- +goose Up
CREATE TABLE agent_namespace (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 id uuid NOT NULL DEFAULT gen_random_uuid()
);
INSERT INTO agent_namespace(singleton) VALUES(true);
CREATE TABLE agents (
 id uuid PRIMARY KEY,
 asset_id uuid NOT NULL UNIQUE REFERENCES assets(id),
 agent_id text NOT NULL UNIQUE,
 installation_id uuid NOT NULL,
 identity_epoch integer NOT NULL CHECK(identity_epoch>0),
 source_kind text NOT NULL CHECK(source_kind IN('ecs','dmi','machine_id','persistent_random')),
 source_digest text NOT NULL,
 status text NOT NULL CHECK(status IN('PENDING','ACTIVE','REVOKED')),
 hostname text NOT NULL,
 platform text NOT NULL,
 architecture text NOT NULL,
 agent_version text NOT NULL,
 version integer NOT NULL DEFAULT 1,
 last_seen timestamptz,
 latest_sample jsonb,
 latest_collected_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE agent_enrollments (
 id uuid PRIMARY KEY,
 asset_id uuid NOT NULL REFERENCES assets(id),
 asset_version integer NOT NULL,
 token_hash text NOT NULL UNIQUE,
 allow_rebind boolean NOT NULL,
 actor_id uuid NOT NULL REFERENCES users(id),
 reason text NOT NULL,
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 request_id uuid,
 csr_digest text,
 response jsonb,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_enrollments_asset_idx ON agent_enrollments(asset_id,expires_at);
CREATE TABLE agent_events (
 id uuid PRIMARY KEY,
 agent_pk uuid NOT NULL REFERENCES agents(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 event_type text NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE agent_credentials (
 serial text PRIMARY KEY,
 agent_pk uuid NOT NULL REFERENCES agents(id),
 identity_epoch integer NOT NULL,
 fingerprint text NOT NULL UNIQUE,
 certificate text NOT NULL,
 request_id uuid NOT NULL,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(agent_pk,request_id)
);
CREATE TABLE agent_telemetry_sessions (
 agent_pk uuid NOT NULL REFERENCES agents(id),
 boot_id uuid NOT NULL,
 last_sequence bigint NOT NULL,
 last_digest text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(agent_pk,boot_id)
);
INSERT INTO role_permissions(role_id,permission)
SELECT id,permission FROM roles CROSS JOIN unnest(ARRAY['agent.read','agent.enroll','agent.confirm','agent.rebind','agent.revoke','agent.metrics.read']) permission WHERE code='platform_admin' ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission LIKE 'agent.%';
DROP TABLE agent_telemetry_sessions,agent_credentials,agent_enrollments,agent_events,agents,agent_namespace;
