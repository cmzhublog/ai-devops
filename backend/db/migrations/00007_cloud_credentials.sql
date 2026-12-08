-- +goose Up
CREATE TABLE cloud_account_credentials (
 account_id uuid PRIMARY KEY REFERENCES cloud_accounts(id),
 access_key_id text NOT NULL CHECK(length(access_key_id) BETWEEN 16 AND 128),
 secret_ciphertext text NOT NULL CHECK(secret_ciphertext LIKE 'v1:%'),
 updated_at timestamptz NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE cloud_account_credentials;
