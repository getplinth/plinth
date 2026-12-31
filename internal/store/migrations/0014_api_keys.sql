-- API keys let another system, such as a ticketing tool, call Plinth. Each key
-- has its own row in users, so its requests are recorded under its own name.
ALTER TABLE users DROP CONSTRAINT users_auth_source_check;
ALTER TABLE users ADD CONSTRAINT users_auth_source_check CHECK (auth_source IN ('oidc', 'local', 'api_key'));

CREATE TABLE api_keys (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      uuid NOT NULL REFERENCES users(id),
  name         text UNIQUE NOT NULL,     -- never reused, so the audit log stays clear
  key_hash     bytea UNIQUE NOT NULL,    -- SHA-256; the key itself is not stored
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL,
  last_used_at timestamptz,
  revoked_at   timestamptz
);
