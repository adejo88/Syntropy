-- Syntropy Phase 0 core schema (IF-API-PG)
-- Auth: apply as syntropy_migrate

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";

-- -----------------------------------------------------------------------------
-- 1. Identity / tenancy
-- -----------------------------------------------------------------------------

CREATE TABLE organizations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'suspended', 'deleted')),
    grace_policy    JSONB NOT NULL DEFAULT '{
                        "enabled": true,
                        "max_duration_sec": 300,
                        "grace_grants_per_mac_per_hour": 3,
                        "grace_grants_per_ip_per_hour": 5,
                        "grace_grants_per_phone_per_day": 10,
                        "payment_intent_ttl_sec": 3600,
                        "late_fulfill_days": 7
                    }'::jsonb,
    radius_secret_ciphertext   BYTEA,
    radius_secret_dek_wrapped  BYTEA,
    radius_secret_kms_key_id   TEXT,
    radius_secret_key_version  INT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           CITEXT NOT NULL,
    password_hash   TEXT NOT NULL,
    display_name    TEXT,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'disabled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT users_email_unique UNIQUE (email)
);

CREATE TABLE org_members (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role            TEXT NOT NULL
                    CHECK (role IN ('owner', 'admin', 'cashier', 'viewer')),
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'invited', 'disabled')),
    invited_at      TIMESTAMPTZ,
    joined_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, user_id)
);

CREATE INDEX idx_org_members_user ON org_members(user_id);
CREATE INDEX idx_org_members_org ON org_members(org_id);

CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_user_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_agent_id  UUID,
    actor_type      TEXT NOT NULL DEFAULT 'user'
                    CHECK (actor_type IN ('user', 'agent', 'system')),
    action          TEXT NOT NULL,
    entity_type     TEXT,
    entity_id       UUID,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip              INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_audit_logs_org_created ON audit_logs(org_id, created_at DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs(org_id, action, created_at DESC);

-- -----------------------------------------------------------------------------
-- 2. Credentials (BYOK + comms)
-- -----------------------------------------------------------------------------

CREATE TABLE paystack_credentials (
    org_id                  UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    public_key              TEXT NOT NULL,
    secret_ciphertext       BYTEA NOT NULL,
    secret_dek_wrapped      BYTEA NOT NULL,
    kms_key_id              TEXT NOT NULL,
    key_version             INT NOT NULL,
    webhook_path_token      TEXT NOT NULL UNIQUE,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by_user_id      UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE comms_credentials (
    org_id                          UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    termii_api_key_ciphertext       BYTEA,
    termii_api_key_dek_wrapped      BYTEA,
    termii_sender_id                TEXT,
    whatsapp_api_url                TEXT,
    whatsapp_token_ciphertext       BYTEA,
    whatsapp_token_dek_wrapped      BYTEA,
    telegram_bot_token_ciphertext   BYTEA,
    telegram_bot_token_dek_wrapped  BYTEA,
    telegram_chat_id                TEXT,
    telegram_webhook_path_token     TEXT UNIQUE,
    kms_key_id                      TEXT,
    key_version                     INT,
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- -----------------------------------------------------------------------------
-- 3. Fleet stubs (sites & routers) for Phase 0 schema completeness
-- -----------------------------------------------------------------------------

CREATE TABLE sites (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    timezone        TEXT DEFAULT 'Africa/Lagos',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, name)
);

CREATE INDEX idx_sites_org ON sites(org_id);

CREATE TABLE routers (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    site_id                 UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    name                    TEXT NOT NULL,
    portal_slug             TEXT NOT NULL,
    nas_identifier          TEXT NOT NULL,
    enforcement_mode        TEXT NOT NULL DEFAULT 'radius'
                            CHECK (enforcement_mode IN ('radius', 'socket')),
    hotspot_login_base_url  TEXT,
    wg_public_key           TEXT,
    wg_allowed_ip           INET,
    radius_secret_ciphertext    BYTEA,
    radius_secret_dek_wrapped   BYTEA,
    radius_secret_kms_key_id    TEXT,
    radius_secret_key_version   INT,
    api_user_ciphertext     BYTEA,
    api_user_dek_wrapped    BYTEA,
    api_pass_ciphertext     BYTEA,
    api_pass_dek_wrapped    BYTEA,
    api_kms_key_id          TEXT,
    api_key_version         INT,
    status                  TEXT NOT NULL DEFAULT 'pending'
                            CHECK (status IN ('pending', 'online', 'offline', 'disabled')),
    last_handshake_at       TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, name),
    CONSTRAINT routers_portal_slug_unique UNIQUE (portal_slug),
    CONSTRAINT routers_nas_identifier_unique UNIQUE (nas_identifier),
    CONSTRAINT routers_portal_slug_format CHECK (portal_slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$')
);

CREATE INDEX idx_routers_org ON routers(org_id);
CREATE INDEX idx_routers_site ON routers(site_id);
CREATE INDEX idx_routers_status ON routers(org_id, status);

-- -----------------------------------------------------------------------------
-- 4. Transactional outbox stub
-- -----------------------------------------------------------------------------

CREATE TABLE outbox (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    aggregate_type  TEXT NOT NULL,
    aggregate_id    UUID NOT NULL,
    event_type      TEXT NOT NULL
                    CHECK (event_type IN (
                        'provision',
                        'upgrade',
                        'revoke',
                        'coa_disconnect',
                        'send_sms',
                        'send_whatsapp',
                        'send_telegram'
                    )),
    payload         JSONB NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'processing', 'done', 'dead')),
    attempts        INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    processed_at    TIMESTAMPTZ
);

CREATE INDEX idx_outbox_claim ON outbox(status, next_attempt_at)
    WHERE status IN ('pending', 'processing');
CREATE INDEX idx_outbox_aggregate ON outbox(aggregate_type, aggregate_id);

-- -----------------------------------------------------------------------------
-- 5. Refresh tokens (member auth)
-- -----------------------------------------------------------------------------

CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    token_hash      BYTEA NOT NULL UNIQUE,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_refresh_tokens_user ON refresh_tokens(user_id)
    WHERE revoked_at IS NULL;

-- Grants for app role (roles created by initdb; if missing, migrate user is superuser in CI)
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
