-- Phase 0.5 / 1: packages, payments, entitlements, FreeRADIUS SQL

-- Packages
CREATE TABLE packages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    service_type    TEXT NOT NULL DEFAULT 'hotspot'
                    CHECK (service_type IN ('hotspot', 'pppoe')),
    price_kobo      BIGINT NOT NULL CHECK (price_kobo >= 5000),
    duration_sec    INT NOT NULL CHECK (duration_sec > 0),
    data_bytes      BIGINT CHECK (data_bytes IS NULL OR data_bytes > 0),
    rate_limit      TEXT NOT NULL,
    shared_users    INT NOT NULL DEFAULT 1 CHECK (shared_users >= 1),
    framed_pool     TEXT,
    active          BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, name, service_type)
);

CREATE INDEX idx_packages_org_active ON packages(org_id, active) WHERE active = true;

-- Payment intents
CREATE TABLE payment_intents (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id                   UUID NOT NULL REFERENCES routers(id),
    package_id                  UUID NOT NULL REFERENCES packages(id),
    amount_kobo                 BIGINT NOT NULL CHECK (amount_kobo >= 5000),
    currency                    CHAR(3) NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    package_snapshot            JSONB NOT NULL,
    phone                       TEXT,
    email                       TEXT,
    mac_address                 MACADDR,
    client_ip                   INET,
    paystack_reference          TEXT NOT NULL,
    status                      TEXT NOT NULL
                                CHECK (status IN (
                                    'created',
                                    'checkout_opened',
                                    'awaiting_customer_payment',
                                    'grace_active',
                                    'paid',
                                    'fulfillment_pending',
                                    'fulfilled',
                                    'grace_expired',
                                    'payment_rejected',
                                    'expired',
                                    'refunded',
                                    'disputed'
                                )),
    channel                     TEXT,
    channel_preference          TEXT,
    va_account_number           TEXT,
    va_bank                     TEXT,
    va_account_name             TEXT,
    va_expires_at               TIMESTAMPTZ,
    grace_access_until          TIMESTAMPTZ,
    grace_consumed              BOOLEAN NOT NULL DEFAULT false,
    payment_intent_expires_at   TIMESTAMPTZ NOT NULL,
    paid_at                     TIMESTAMPTZ,
    late_fulfill_until          TIMESTAMPTZ,
    idempotency_key             TEXT,
    access_code                 TEXT,
    authorization_url           TEXT,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT payment_intents_paystack_reference_unique UNIQUE (paystack_reference)
);

CREATE UNIQUE INDEX idx_payment_intents_org_idempotency
    ON payment_intents(org_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX idx_payment_intents_org_status ON payment_intents(org_id, status);
CREATE INDEX idx_payment_intents_router ON payment_intents(router_id);

CREATE TABLE payments (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    intent_id                   UUID NOT NULL REFERENCES payment_intents(id),
    paystack_reference          TEXT NOT NULL,
    paystack_transaction_id     NUMERIC(20, 0) NOT NULL,
    amount_kobo                 BIGINT NOT NULL CHECK (amount_kobo > 0),
    channel                     TEXT,
    paid_at                     TIMESTAMPTZ,
    raw_event                   JSONB,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT payments_paystack_reference_unique UNIQUE (paystack_reference),
    CONSTRAINT payments_paystack_transaction_id_unique UNIQUE (paystack_transaction_id)
);

CREATE INDEX idx_payments_intent ON payments(intent_id);

-- Entitlements + session bindings
CREATE TABLE entitlements (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id                   UUID REFERENCES routers(id),
    site_id                     UUID REFERENCES sites(id),
    service_type                TEXT NOT NULL DEFAULT 'hotspot'
                                CHECK (service_type IN ('hotspot', 'pppoe')),
    source                      TEXT NOT NULL
                                CHECK (source IN ('payment', 'voucher', 'grace', 'admin', 'recharge')),
    source_id                   UUID,
    package_snapshot            JSONB NOT NULL,
    starts_at                   TIMESTAMPTZ NOT NULL,
    expires_at                  TIMESTAMPTZ NOT NULL,
    bytes_limit                 BIGINT,
    bytes_used                  BIGINT NOT NULL DEFAULT 0 CHECK (bytes_used >= 0),
    status                      TEXT NOT NULL DEFAULT 'pending_fulfillment'
                                CHECK (status IN (
                                    'pending_fulfillment', 'grace', 'active', 'expired', 'revoked'
                                )),
    restore_token_hash          BYTEA,
    phone                       TEXT,
    pppoe_username              TEXT,
    credentials_delivered_at    TIMESTAMPTZ,
    payment_intent_id           UUID REFERENCES payment_intents(id),
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (expires_at > starts_at)
);

CREATE INDEX idx_entitlements_org_status ON entitlements(org_id, status);
CREATE INDEX idx_entitlements_intent ON entitlements(payment_intent_id)
    WHERE payment_intent_id IS NOT NULL;

CREATE TABLE session_bindings (
    entitlement_id      UUID PRIMARY KEY REFERENCES entitlements(id) ON DELETE CASCADE,
    mac_address         MACADDR,
    framed_ip           INET,
    nas_id              UUID REFERENCES routers(id),
    nas_identifier      TEXT,
    nas_ip_address      INET,
    radius_username     TEXT NOT NULL,
    acct_session_id     TEXT,
    wg_coa_target_ip    INET,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT session_bindings_radius_username_unique UNIQUE (radius_username)
);

CREATE INDEX idx_session_bindings_acct ON session_bindings(acct_session_id)
    WHERE acct_session_id IS NOT NULL;

-- WireGuard desired peer state (hub-agent sync)
CREATE TABLE wg_peers (
    router_id           UUID PRIMARY KEY REFERENCES routers(id) ON DELETE CASCADE,
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    public_key          TEXT NOT NULL,
    allowed_ip          INET NOT NULL,
    endpoint            TEXT,
    persistent_keepalive INT NOT NULL DEFAULT 25,
    last_handshake_at   TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- FreeRADIUS operational tables
CREATE TABLE nas (
    id              SERIAL PRIMARY KEY,
    nasname         TEXT NOT NULL,
    shortname       TEXT,
    type            TEXT DEFAULT 'other',
    ports           INT,
    secret          TEXT NOT NULL,
    server          TEXT,
    community       TEXT,
    description     TEXT,
    org_id          UUID,
    router_id       UUID
);

CREATE UNIQUE INDEX idx_nas_shortname ON nas(shortname);

CREATE TABLE radcheck (
    id              SERIAL PRIMARY KEY,
    username        TEXT NOT NULL DEFAULT '',
    attribute       TEXT NOT NULL DEFAULT '',
    op              VARCHAR(2) NOT NULL DEFAULT '==',
    value           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_radcheck_username ON radcheck(username);

CREATE TABLE radreply (
    id              SERIAL PRIMARY KEY,
    username        TEXT NOT NULL DEFAULT '',
    attribute       TEXT NOT NULL DEFAULT '',
    op              VARCHAR(2) NOT NULL DEFAULT '=',
    value           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_radreply_username ON radreply(username);

CREATE TABLE radusergroup (
    id              SERIAL PRIMARY KEY,
    username        TEXT NOT NULL DEFAULT '',
    groupname       TEXT NOT NULL DEFAULT '',
    priority        INT NOT NULL DEFAULT 1
);

CREATE INDEX idx_radusergroup_username ON radusergroup(username);

CREATE TABLE radacct (
    radacctid           BIGSERIAL PRIMARY KEY,
    acctsessionid       TEXT NOT NULL DEFAULT '',
    acctuniqueid        TEXT NOT NULL DEFAULT '',
    username            TEXT NOT NULL DEFAULT '',
    realm               TEXT,
    nasipaddress        INET NOT NULL DEFAULT '0.0.0.0',
    nasportid           TEXT,
    nasporttype         TEXT,
    acctstarttime       TIMESTAMPTZ,
    acctupdatetime      TIMESTAMPTZ,
    acctstoptime        TIMESTAMPTZ,
    acctinterval        BIGINT,
    acctsessiontime     BIGINT,
    acctauthentic       TEXT,
    connectinfo_start   TEXT,
    connectinfo_stop    TEXT,
    acctinputoctets     BIGINT,
    acctoutputoctets    BIGINT,
    calledstationid     TEXT,
    callingstationid    TEXT,
    acctterminatecause  TEXT,
    servicetype         TEXT,
    framedprotocol      TEXT,
    framedipaddress     INET,
    class               TEXT
);

CREATE UNIQUE INDEX idx_radacct_acctuniqueid ON radacct(acctuniqueid);
CREATE INDEX idx_radacct_username ON radacct(username);
CREATE INDEX idx_radacct_session_active ON radacct(username, acctstoptime)
    WHERE acctstoptime IS NULL;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
