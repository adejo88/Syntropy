-- Syntropy organization for an Authula session. The EdDSA token does not
-- carry org, role, or plat. Authula's own tables are not created here.

CREATE TABLE identity_sessions (
    session_id text PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    org_id     uuid NOT NULL REFERENCES organizations (id),
    role       text NOT NULL,
    plat       boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX identity_sessions_user_id_idx ON identity_sessions (user_id);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE identity_links, identity_sessions TO syntropy_app;
  END IF;
END $$;
