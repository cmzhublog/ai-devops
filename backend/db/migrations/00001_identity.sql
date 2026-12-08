-- +goose Up
CREATE TABLE departments (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    parent_id uuid REFERENCES departments(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (parent_id, name)
);
CREATE TABLE department_closure (
    ancestor_id uuid NOT NULL REFERENCES departments(id),
    descendant_id uuid NOT NULL REFERENCES departments(id),
    depth integer NOT NULL CHECK (depth >= 0),
    PRIMARY KEY (ancestor_id, descendant_id)
);
CREATE TABLE users (
    id uuid PRIMARY KEY,
    username text NOT NULL UNIQUE CHECK (username ~ '^[a-zA-Z0-9_.-]{3,64}$'),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 80),
    department_id uuid NOT NULL REFERENCES departments(id),
    password_hash text NOT NULL,
    active boolean NOT NULL DEFAULT true,
    auth_version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE roles (
    id uuid PRIMARY KEY,
    code text NOT NULL UNIQUE,
    name text NOT NULL
);
CREATE TABLE role_permissions (
    role_id uuid NOT NULL REFERENCES roles(id),
    permission text NOT NULL,
    PRIMARY KEY (role_id, permission)
);
CREATE TABLE role_bindings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id),
    role_id uuid NOT NULL REFERENCES roles(id),
    scope_kind text NOT NULL CHECK (scope_kind IN ('all', 'department', 'department_tree')),
    department_id uuid REFERENCES departments(id),
    expires_at timestamptz,
    CHECK ((scope_kind = 'all') = (department_id IS NULL))
);
CREATE INDEX role_bindings_user_idx ON role_bindings(user_id);
CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id),
    csrf_token text NOT NULL,
    auth_version integer NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);
CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    actor_id uuid REFERENCES users(id),
    action text NOT NULL,
    object_id uuid,
    request_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE rate_limits (
    key_hash text PRIMARY KEY,
    attempts integer NOT NULL,
    reset_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE rate_limits, audit_events, sessions, role_bindings, role_permissions, roles, users, department_closure, departments;
