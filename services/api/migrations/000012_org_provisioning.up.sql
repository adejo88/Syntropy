-- Org network plane inventory + provision jobs (VPS onboarding).
-- No seed organizations.

CREATE TABLE IF NOT EXISTS org_network_profiles (
    org_id                   UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    status                   TEXT NOT NULL DEFAULT 'pending'
                             CHECK (status IN ('pending', 'provisioning', 'ready', 'failed')),
    wg_interface_name        TEXT NOT NULL DEFAULT 'wg-syntropy',
    wg_endpoint_host         TEXT,
    wg_endpoint_port         INT NOT NULL DEFAULT 51820,
    wg_hub_public_key        TEXT,
    wg_hub_private_key_ref   TEXT,
    wg_subnet                CIDR,
    wg_next_peer_octet       INT NOT NULL DEFAULT 2,
    radius_host              TEXT,
    radius_auth_port         INT NOT NULL DEFAULT 1812,
    radius_acct_port         INT NOT NULL DEFAULT 1813,
    radius_service_unit      TEXT,
    freeradius_version       TEXT,
    hub_agent_base_url       TEXT NOT NULL DEFAULT 'http://127.0.0.1:8090',
    hub_agent_healthy_at     TIMESTAMPTZ,
    install_log_ref          TEXT,
    provisioned_at           TIMESTAMPTZ,
    last_error               TEXT,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS org_provision_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    owner_user_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'queued'
                    CHECK (status IN ('queued', 'running', 'ready', 'failed')),
    steps           JSONB NOT NULL DEFAULT '[]'::jsonb,
    percent         INT NOT NULL DEFAULT 0 CHECK (percent >= 0 AND percent <= 100),
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_org_provision_jobs_org
    ON org_provision_jobs(org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS host_service_inventory (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_name        TEXT NOT NULL,
    version             TEXT,
    listen              TEXT,
    unit_or_container   TEXT,
    healthy             BOOLEAN NOT NULL DEFAULT false,
    checked_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metadata            JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT host_service_inventory_name_unique UNIQUE (service_name)
);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
