-- Zero-touch bootstrap: store generated .rsc, serve via one-time path token

CREATE TABLE IF NOT EXISTS router_bootstrap_artifacts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id           UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    path_token          TEXT NOT NULL,
    mode                TEXT NOT NULL DEFAULT 'full'
                        CHECK (mode IN ('full', 'vpn_only')),
    rsc_body            TEXT NOT NULL,
    zero_touch_cmd      TEXT NOT NULL,
    download_url        TEXT NOT NULL,
    expires_at          TIMESTAMPTZ NOT NULL,
    max_downloads       INT NOT NULL DEFAULT 10 CHECK (max_downloads > 0),
    download_count      INT NOT NULL DEFAULT 0 CHECK (download_count >= 0),
    last_downloaded_at  TIMESTAMPTZ,
    revoked_at          TIMESTAMPTZ,
    created_by_user_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT router_bootstrap_artifacts_path_token_unique UNIQUE (path_token)
);

CREATE INDEX IF NOT EXISTS idx_bootstrap_artifacts_router
    ON router_bootstrap_artifacts(router_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_bootstrap_artifacts_token_active
    ON router_bootstrap_artifacts(path_token)
    WHERE revoked_at IS NULL;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
