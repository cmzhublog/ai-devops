-- +goose Up
ALTER TABLE users ADD COLUMN identity_source text NOT NULL DEFAULT 'local' CHECK(identity_source IN('local','ldap'));
ALTER TABLE users ADD COLUMN directory_subject text;
CREATE UNIQUE INDEX users_directory_subject_unique ON users(directory_subject) WHERE directory_subject IS NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_directory_identity CHECK((identity_source='ldap')=(directory_subject IS NOT NULL));

-- +goose Down
ALTER TABLE users DROP CONSTRAINT users_directory_identity;
DROP INDEX users_directory_subject_unique;
ALTER TABLE users DROP COLUMN identity_source,DROP COLUMN directory_subject;
