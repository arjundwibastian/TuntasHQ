-- Existing identities stay intact and require deliberate, individual provisioning.
ALTER TABLE reporters ADD COLUMN username text UNIQUE;
ALTER TABLE reporters ADD COLUMN password_hash text;
ALTER TABLE reporters ADD CONSTRAINT reporter_credentials_paired CHECK (
  (username IS NULL) = (password_hash IS NULL)
);
ALTER TABLE reporters ADD CONSTRAINT reporter_username_normalized CHECK (
  username IS NULL OR (username = lower(username) AND username ~ '^[a-z0-9][a-z0-9._-]{2,63}$')
);
CREATE TABLE reporter_sessions (
  token_hash text PRIMARY KEY CHECK (token_hash ~ '^[a-f0-9]{64}$'),
  reporter_id uuid NOT NULL REFERENCES reporters(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX reporter_sessions_owner ON reporter_sessions(reporter_id);
CREATE INDEX reporter_sessions_expiry ON reporter_sessions(expires_at);
CREATE INDEX portal_ticket_department ON tickets(department_name,created_at DESC,id DESC);
