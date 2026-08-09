-- Router setup wizard: setup state, identity fields, desired network config, apply jobs

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS location TEXT,
    ADD COLUMN IF NOT EXISTS description TEXT,
    ADD COLUMN IF NOT EXISTS hotspot_dns_name TEXT,
    ADD COLUMN IF NOT EXISTS wan_interface TEXT NOT NULL DEFAULT 'ether1',
    ADD COLUMN IF NOT EXISTS setup_state TEXT NOT NULL DEFAULT 'draft',
    ADD COLUMN IF NOT EXISTS allow_offline_config BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS desired_network_config JSONB,
    ADD COLUMN IF NOT EXISTS last_apply_report JSONB,
    ADD COLUMN IF NOT EXISTS last_interfaces JSONB,
    ADD COLUMN IF NOT EXISTS last_interfaces_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS setup_completed_at TIMESTAMPTZ;

-- setup_state values (soft check via app; allow evolution)
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'routers_setup_state_check'
  ) THEN
    ALTER TABLE routers
      ADD CONSTRAINT routers_setup_state_check
      CHECK (setup_state IN (
        'draft',
        'details_saved',
        'bootstrap_issued',
        'tunnel_pending',
        'online',
        'services_draft',
        'services_applied',
        'setup_failed',
        'apply_failed'
      ));
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS router_config_jobs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id           UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    requested_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    status              TEXT NOT NULL DEFAULT 'queued'
                        CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    payload             JSONB NOT NULL DEFAULT '{}'::jsonb,
    apply_rsc           TEXT,
    zero_touch_cmd      TEXT,
    download_url        TEXT,
    path_token          TEXT,
    result_report       JSONB,
    error_message       TEXT,
    expires_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at          TIMESTAMPTZ,
    finished_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_router_config_jobs_path_token
    ON router_config_jobs(path_token)
    WHERE path_token IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_router_config_jobs_router
    ON router_config_jobs(router_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_routers_setup_state
    ON routers(org_id, setup_state);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
