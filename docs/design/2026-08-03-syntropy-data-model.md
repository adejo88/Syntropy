# Syntropy Data Model (Authoritative DDL)

| Field | Value |
| :--- | :--- |
| **Document type** | Data model / PostgreSQL production DDL |
| **Product** | Syntropy (Salanium Technologies) |
| **Version** | `1.0.0` |
| **Status** | Implementation-ready (migrations source) |
| **Date** | 2026-08-03 |
| **PostgreSQL** | 16+ |
| **Supersedes (column authority)** | redesign §9 + HLD §13 follow-ups + PRD org members |
| **Related** | Domain model · HLD · redesign RADIUS maps · [Brand](../brand/syntropy-brand-identity.md) |

---

## 1. Scope

This document is the **authoritative application + FreeRADIUS SQL schema** for Syntropy implementers (**Core** app DB + **Radius** SQL). Migrations must match this DDL (modulo migration tool syntax). Product meaning lives in the domain model; this file freezes tables, constraints, indexes, and multi-tenancy rules.

**Hostnames (SaaS reference):** `api.syntropy.io` (Core), `gate.syntropy.io` (Gate), `app.syntropy.io` (admin/Pulse), `radius.syntropy.io` (Radius).
### 1.1 What this extends vs redesign §9

| Addition / freeze | Why |
| :--- | :--- |
| `users`, `org_members` | PRD FR-AUTH; missing in redesign |
| `agents.pin_hash` | Agent auth |
| `routers.nas_identifier` UNIQUE NOT NULL, `portal_slug`, `hotspot_login_base_url` | HLD portal + RADIUS |
| Org RADIUS secret envelope columns | CGNAT catch-all secret |
| `session_bindings` CoA columns | `acct_session_id`, nas fields, wg CoA target |
| `entitlements.status` includes `pending_fulfillment` | HLD wire enum |
| `entitlements.credentials_delivered_at` | Once-only Hotspot login reveal |
| `audit_logs` | FR-AUTH-05 |
| FreeRADIUS `nas`, `radcheck`, `radreply`, `radacct` (+ optional `radusergroup`) | AAA |
| Dual-store note for `nas.secret` | HLD §9.3.6 |

---

## 2. ER Overview

```mermaid
erDiagram
  organizations ||--o{ org_members : has
  users ||--o{ org_members : joins
  organizations ||--o| paystack_credentials : byok
  organizations ||--o| comms_credentials : config
  organizations ||--o{ sites : has
  organizations ||--o{ packages : has
  organizations ||--o{ agents : has
  organizations ||--o{ payment_intents : has
  organizations ||--o{ entitlements : has
  organizations ||--o{ vouchers : has
  organizations ||--o{ expense_ledger : has
  organizations ||--o{ audit_logs : has
  organizations ||--o{ outbox : has
  sites ||--o{ routers : hosts
  routers ||--o{ payment_intents : from
  packages ||--o{ payment_intents : priced_by_snapshot
  payment_intents ||--o| payments : settles
  payment_intents ||--o{ entitlements : sources
  entitlements ||--o| session_bindings : binds
  agents ||--o{ wallet_ledger : ledger
  agents ||--o{ vouchers : issues
  vouchers ||--o| entitlements : redeems_to
```

### 2.1 Schemas / ownership

| Schema area | Writer | Reader |
| :--- | :--- | :--- |
| App domain tables | C-API, C-WRK | C-API, C-WRK |
| `radcheck` / `radreply` / `nas` | C-WRK radiuswriter, fleet on bootstrap | FreeRADIUS |
| `radacct` | FreeRADIUS only | C-WRK acctsync |
| Outbox | C-API enqueue; C-WRK claim | — |

**DB roles (recommended):**

| Role | Rights |
| :--- | :--- |
| `syntropy_migrate` | DDL |
| `syntropy_app` | DML app tables + SELECT radacct; INSERT/UPDATE/DELETE radcheck, radreply, nas |
| `syntropy_radius` | SELECT radcheck/radreply/nas; INSERT/UPDATE radacct (FreeRADIUS) |
| Next.js | **none** |

---

## 3. Multi-tenancy rules

1. Every business row (except `users`) carries `org_id` or is reachable only via org-scoped parent.
2. API never trusts client-only `org_id`; JWT claim + ownership join.
3. Portal resolves `portal_slug` → router → `org_id` server-side.
4. FreeRADIUS stock tables have **no** `org_id`; isolation via globally unique usernames + nas_identifier hygiene + secrets.
5. Soft-delete org: set `organizations.status = 'deleted'`; purge job later.

---

## 4. Dual-store: RADIUS secret

| Store | Column / location | Form | Access |
| :--- | :--- | :--- | :--- |
| **App SoR** | `organizations.radius_secret_ciphertext` (+ DEK wrap) | Envelope encrypted | Decrypt for bootstrap / materialize only |
| **Operational FR** | FreeRADIUS `nas.secret` and/or `clients.conf` catch-all | **Plaintext** | Written only by fleet/radiuswriter; restricted DB role |

**Policy:** generate org RADIUS secret at org create (or first router); all org routers bootstrap the same client secret; rotation updates app + FR + re-bootstrap. Disk encryption + role ACL on operational plaintext. Lab-only platform-wide secret: `LAB_SINGLE_RADIUS_SECRET=1`.

---

## 5. Hotspot password strategy

| Approach | Phase 1 freeze |
| :--- | :--- |
| Preferred | Password only in `radcheck` (`Cleartext-Password`); **no** app plaintext column |
| Reveal | `GET /v1/portal/entitlements/{id}/hotspot_login` reads FR (or short-lived worker cache) **or** generates at provision, returns once, stores only in radcheck |
| Stamp | `entitlements.credentials_delivered_at` set on first successful reveal |
| Regenerate | New password in radcheck; clear `credentials_delivered_at`; audit_log; optional DM |
| Optional later | App `password_ciphertext` envelope if FR read is undesirable — **not default** |

---

## 6. Full PostgreSQL DDL

```sql
-- =============================================================================
-- Syntropy production schema (PostgreSQL 16)
-- Brand: Syntropy | Auth: migrations as syntropy_migrate
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
-- uuid_generate_v4 optional; prefer gen_random_uuid() from pgcrypto/pg16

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
    -- Org-scoped RADIUS packet-auth secret (app SoR, envelope)
    radius_secret_ciphertext   BYTEA,
    radius_secret_dek_wrapped  BYTEA,
    radius_secret_kms_key_id   TEXT,
    radius_secret_key_version  INT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           CITEXT NOT NULL,  -- or TEXT + lower() unique index
    password_hash   TEXT NOT NULL,
    display_name    TEXT,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'disabled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT users_email_unique UNIQUE (email)
);

-- If citext not available:
-- CREATE UNIQUE INDEX users_email_unique ON users (lower(email));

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
    actor_agent_id  UUID,  -- FK added after agents table (or leave unconstrained + app check)
    actor_type      TEXT NOT NULL DEFAULT 'user'
                    CHECK (actor_type IN ('user', 'agent', 'system')),
    action          TEXT NOT NULL,
    -- e.g. paystack_credentials.update, wallet.topup, entitlement.revoke,
    -- entitlement.regenerate_credentials, member.invite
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
-- 3. Fleet: sites & routers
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
    hotspot_login_base_url  TEXT,  -- e.g. http://10.10.0.1/login
    wg_public_key           TEXT,
    wg_allowed_ip           INET,
    -- Optional denormalized copy of org RADIUS secret envelope (or null → use org)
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
-- 4. Catalog: packages
-- -----------------------------------------------------------------------------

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
    -- PPPoE optional pool / static hint in metadata
    framed_pool     TEXT,
    active          BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, name, service_type)
);

CREATE INDEX idx_packages_org_active ON packages(org_id, active) WHERE active = true;

-- -----------------------------------------------------------------------------
-- 5. Payments
-- -----------------------------------------------------------------------------

CREATE TABLE payment_intents (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id                   UUID NOT NULL REFERENCES routers(id),
    package_id                  UUID NOT NULL REFERENCES packages(id),
    amount_kobo                 BIGINT NOT NULL CHECK (amount_kobo >= 5000),
    currency                    CHAR(3) NOT NULL DEFAULT 'NGN'
                                CHECK (currency = 'NGN'),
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
    channel                     TEXT
                                CHECK (channel IS NULL OR channel IN (
                                    'card', 'ussd', 'bank_transfer', 'other'
                                )),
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
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT payment_intents_paystack_reference_unique UNIQUE (paystack_reference)
);

CREATE UNIQUE INDEX idx_payment_intents_org_idempotency
    ON payment_intents(org_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX idx_payment_intents_org_status ON payment_intents(org_id, status);
CREATE INDEX idx_payment_intents_router ON payment_intents(router_id);
CREATE INDEX idx_payment_intents_expires ON payment_intents(payment_intent_expires_at)
    WHERE status IN ('created', 'checkout_opened', 'awaiting_customer_payment', 'grace_active', 'grace_expired');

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

CREATE INDEX idx_payments_org_paid ON payments(org_id, paid_at DESC);
CREATE INDEX idx_payments_intent ON payments(intent_id);

-- -----------------------------------------------------------------------------
-- 6. Access: entitlements & session bindings
-- -----------------------------------------------------------------------------

CREATE TABLE entitlements (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id                   UUID REFERENCES routers(id),
    site_id                     UUID REFERENCES sites(id),
    service_type                TEXT NOT NULL DEFAULT 'hotspot'
                                CHECK (service_type IN ('hotspot', 'pppoe')),
    source                      TEXT NOT NULL
                                CHECK (source IN (
                                    'payment', 'voucher', 'grace', 'admin', 'recharge'
                                )),
    source_id                   UUID,
    package_snapshot            JSONB NOT NULL,
    starts_at                   TIMESTAMPTZ NOT NULL,
    expires_at                  TIMESTAMPTZ NOT NULL,
    bytes_limit                 BIGINT,
    bytes_used                  BIGINT NOT NULL DEFAULT 0 CHECK (bytes_used >= 0),
    status                      TEXT NOT NULL DEFAULT 'pending_fulfillment'
                                CHECK (status IN (
                                    'pending_fulfillment',
                                    'grace',
                                    'active',
                                    'expired',
                                    'revoked'
                                )),
    restore_token_hash          BYTEA,
    phone                       TEXT,
    pppoe_username              TEXT,
    credentials_delivered_at    TIMESTAMPTZ,
    -- No app plaintext password column (preferred): secret lives in radcheck only
    payment_intent_id           UUID REFERENCES payment_intents(id),
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (expires_at > starts_at)
);

CREATE INDEX idx_entitlements_org_status ON entitlements(org_id, status);
CREATE INDEX idx_entitlements_phone ON entitlements(org_id, phone)
    WHERE phone IS NOT NULL;
CREATE INDEX idx_entitlements_expires ON entitlements(expires_at)
    WHERE status IN ('grace', 'active', 'pending_fulfillment');
CREATE INDEX idx_entitlements_intent ON entitlements(payment_intent_id)
    WHERE payment_intent_id IS NOT NULL;
CREATE UNIQUE INDEX idx_entitlements_pppoe_username
    ON entitlements(pppoe_username)
    WHERE pppoe_username IS NOT NULL;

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

CREATE INDEX idx_session_bindings_mac ON session_bindings(mac_address)
    WHERE mac_address IS NOT NULL;
CREATE INDEX idx_session_bindings_acct ON session_bindings(acct_session_id)
    WHERE acct_session_id IS NOT NULL;

-- -----------------------------------------------------------------------------
-- 7. Agents, wallet, vouchers
-- -----------------------------------------------------------------------------

CREATE TABLE agents (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name                    TEXT NOT NULL,
    phone                   TEXT NOT NULL,
    pin_hash                TEXT NOT NULL,
    wallet_balance_kobo     BIGINT NOT NULL DEFAULT 0
                            CHECK (wallet_balance_kobo >= 0),
    commission_rate         NUMERIC(5, 2) NOT NULL DEFAULT 10.00
                            CHECK (commission_rate >= 0 AND commission_rate <= 100),
    status                  TEXT NOT NULL DEFAULT 'active'
                            CHECK (status IN ('active', 'disabled')),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, phone)
);

CREATE INDEX idx_agents_org ON agents(org_id);

-- Deferred FK for audit_logs.actor_agent_id
ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_actor_agent_fk
    FOREIGN KEY (actor_agent_id) REFERENCES agents(id) ON DELETE SET NULL;

CREATE TABLE wallet_ledger (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id                UUID NOT NULL REFERENCES agents(id),
    entry_type              TEXT NOT NULL
                            CHECK (entry_type IN (
                                'topup', 'voucher_issue', 'adjustment', 'reversal'
                            )),
    amount_kobo             BIGINT NOT NULL,
    -- signed: topup > 0, voucher_issue typically negative debit recorded as positive amount + convention
    -- Normative: amount_kobo is signed (credit +, debit -); balance_after always >= 0
    balance_after_kobo      BIGINT NOT NULL CHECK (balance_after_kobo >= 0),
    idempotency_key         TEXT NOT NULL,
    metadata                JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by_user_id      UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, idempotency_key)
);

CREATE INDEX idx_wallet_ledger_agent ON wallet_ledger(agent_id, created_at DESC);

CREATE TABLE voucher_batches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id        UUID REFERENCES agents(id),
    package_id      UUID NOT NULL REFERENCES packages(id),
    quantity        INT NOT NULL CHECK (quantity > 0 AND quantity <= 500),
    unit_price_kobo BIGINT NOT NULL,
    total_debit_kobo BIGINT NOT NULL,
    package_snapshot JSONB NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE vouchers (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code_hash                   BYTEA NOT NULL,
    code_hint                   TEXT,
    package_snapshot            JSONB NOT NULL,
    price_kobo                  BIGINT NOT NULL CHECK (price_kobo >= 0),
    status                      TEXT NOT NULL DEFAULT 'unused'
                                CHECK (status IN ('unused', 'redeemed', 'void', 'expired')),
    reseller_id                 UUID REFERENCES agents(id),
    batch_id                    UUID REFERENCES voucher_batches(id),
    expires_at                  TIMESTAMPTZ,
    redeemed_entitlement_id     UUID REFERENCES entitlements(id),
    redeemed_at                 TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, code_hash)
);

CREATE INDEX idx_vouchers_code_hash ON vouchers(code_hash);
CREATE INDEX idx_vouchers_org_status ON vouchers(org_id, status);
CREATE INDEX idx_vouchers_batch ON vouchers(batch_id);

-- -----------------------------------------------------------------------------
-- 8. Finance / P&L
-- -----------------------------------------------------------------------------

CREATE TABLE expense_ledger (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category        TEXT NOT NULL
                    CHECK (category IN (
                        'bandwidth_transit',
                        'tower_rent',
                        'electricity_fuel',
                        'hardware',
                        'staff_salary',
                        'other'
                    )),
    title           TEXT NOT NULL,
    amount_kobo     BIGINT NOT NULL CHECK (amount_kobo > 0),
    expense_date    DATE NOT NULL,
    notes           TEXT,
    created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    voided_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_expense_ledger_org_date ON expense_ledger(org_id, expense_date DESC)
    WHERE voided_at IS NULL;

-- -----------------------------------------------------------------------------
-- 9. Comms logs
-- -----------------------------------------------------------------------------

CREATE TABLE notification_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    channel         TEXT NOT NULL
                    CHECK (channel IN ('sms_termii', 'whatsapp', 'telegram')),
    recipient       TEXT NOT NULL,
    event_type      TEXT NOT NULL
                    CHECK (event_type IN (
                        'payment_receipt',
                        'expiry_warning',
                        'voucher_delivery',
                        'admin_alert',
                        'restore_link',
                        'otp'
                    )),
    status          TEXT NOT NULL
                    CHECK (status IN ('queued', 'sent', 'failed', 'delivered')),
    provider_ref    TEXT,
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_notification_logs_org ON notification_logs(org_id, created_at DESC);

-- -----------------------------------------------------------------------------
-- 10. Transactional outbox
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
-- 11. Optional: portal rate-limit counters (if not Redis)
-- -----------------------------------------------------------------------------

CREATE TABLE portal_rate_counters (
    id              BIGSERIAL PRIMARY KEY,
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    counter_key     TEXT NOT NULL,
    window_start    TIMESTAMPTZ NOT NULL,
    count           INT NOT NULL DEFAULT 0,
    UNIQUE (org_id, counter_key, window_start)
);

-- -----------------------------------------------------------------------------
-- 12. FreeRADIUS standard tables (subset used by Syntropy)
-- Document columns used; align freeradius-postgresql schema package if preferred.
-- -----------------------------------------------------------------------------

CREATE TABLE nas (
    id              SERIAL PRIMARY KEY,
    nasname         TEXT NOT NULL,           -- often IP; under CGNAT use nas_identifier / dummy
    shortname       TEXT,                    -- = app routers.nas_identifier
    type            TEXT DEFAULT 'other',
    ports           INT,
    secret          TEXT NOT NULL,           -- OPERATIONAL PLAINTEXT (dual-store)
    server          TEXT,
    community       TEXT,
    description     TEXT,
    -- Syntropy extension (optional but recommended):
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

-- Accounting: FreeRADIUS writer only
CREATE TABLE radacct (
    radacctid           BIGSERIAL PRIMARY KEY,
    acctsessionid       TEXT NOT NULL DEFAULT '',
    acctuniqueid        TEXT NOT NULL DEFAULT '',
    username            TEXT NOT NULL DEFAULT '',
    realm               TEXT,
    nasipaddress        INET NOT NULL,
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
    framedipv6address   INET,
    framedipv6prefix    INET,
    framedinterfaceid   TEXT,
    delegatedipv6prefix INET,
    class               TEXT
    -- FreeRADIUS schema variants exist; deploy official schema if packing freeradius-postgresql
);

CREATE UNIQUE INDEX idx_radacct_acctuniqueid ON radacct(acctuniqueid);
CREATE INDEX idx_radacct_username ON radacct(username);
CREATE INDEX idx_radacct_start ON radacct(acctstarttime);
CREATE INDEX idx_radacct_session_active ON radacct(username, acctstoptime)
    WHERE acctstoptime IS NULL;
```

### 6.1 FreeRADIUS columns used by Syntropy (normative map)

| Table | Attribute / column | App usage |
| :--- | :--- | :--- |
| `nas.shortname` | = `routers.nas_identifier` | Inventory / unlang reject unknown |
| `nas.secret` | Org RADIUS secret plaintext | Operational dual-store |
| `nas.nasname` | Placeholder IP or `0.0.0.0` under catch-all | Not primary match for CGNAT |
| `radcheck` | `Cleartext-Password` | Hotspot/PPPoE password |
| `radcheck` | `Simultaneous-Use` | shared_users |
| `radreply` | `Session-Timeout` | Remaining seconds |
| `radreply` | `Mikrotik-Rate-Limit` | rate_limit string |
| `radreply` | `Mikrotik-Recv-Limit` / `Mikrotik-Xmit-Limit` | data caps (+ Gigawords if needed) |
| `radreply` | `Acct-Interim-Interval` | `120` |
| `radreply` | `Service-Type` / `Framed-Protocol` | PPPoE |
| `radreply` | `Framed-IP-Address` / `Framed-Pool` | PPPoE |
| `radacct.acctsessionid` | → `session_bindings.acct_session_id` | CoA key |
| `radacct.callingstationid` | → MAC | Binding |
| `radacct.username` | = radius_username | Join entitlement |
| `radacct` octets | → `entitlements.bytes_used` | acctsync |

### 6.2 Username convention

| Service | `radcheck.username` / `session_bindings.radius_username` |
| :--- | :--- |
| Hotspot | `e_` + lowercase entitlement UUID |
| PPPoE | `entitlements.pppoe_username` (globally unique) |

---

## 7. package_snapshot JSON shape (CHECK soft)

```json
{
  "package_id": "uuid",
  "name": "string",
  "service_type": "hotspot|pppoe",
  "price_kobo": 50000,
  "duration_sec": 3600,
  "data_bytes": null,
  "rate_limit": "2M/5M",
  "shared_users": 1,
  "framed_pool": null
}
```

Application validates; optional JSON Schema in API layer. Snapshot is immutable after row insert.

---

## 8. Indexes & constraint summary

| Concern | Mechanism |
| :--- | :--- |
| Multi-tenant lists | `(org_id, …)` indexes on major tables |
| Portal resolve | `routers.portal_slug` UNIQUE |
| NAS identity | `routers.nas_identifier` UNIQUE |
| Payment idempotency | UNIQUE paystack_reference + transaction_id; optional intent idempotency_key |
| Wallet | CHECK balance ≥ 0; UNIQUE (org_id, idempotency_key) on ledger |
| Voucher | UNIQUE (org_id, code_hash); hash index |
| Outbox claim | Partial index status + next_attempt_at |
| Entitlement expiry sweep | Partial index on expires_at for open statuses |
| RADIUS user | UNIQUE radius_username on session_bindings |

**Atomic wallet debit (application SQL pattern):**

```sql
UPDATE agents
SET wallet_balance_kobo = wallet_balance_kobo - $amount,
    updated_at = NOW()
WHERE id = $agent_id
  AND org_id = $org_id
  AND wallet_balance_kobo >= $amount
RETURNING wallet_balance_kobo;
-- if no row: insufficient funds
-- then INSERT wallet_ledger (...)
```

---

## 9. Migration strategy

### 9.1 Tooling

**Recommended:** [golang-migrate](https://github.com/golang-migrate/migrate) or [goose](https://github.com/pressly/goose).

| Item | Spec |
| :--- | :--- |
| Path | `services/api/migrations/` |
| Naming | `{version}_{slug}.up.sql` / `.down.sql` (golang-migrate) or goose numbered |
| Version | Monotonic integer or timestamp |
| CI | `migrate up` on empty DB; `migrate down` one step on PR smoke |

### 9.2 Suggested migration slices (Phase 0–2)

| Version | Content |
| :--- | :--- |
| 000001 | extensions, organizations, users, org_members, audit_logs |
| 000002 | paystack_credentials, comms_credentials |
| 000003 | sites, routers (portal_slug, nas_identifier) |
| 000004 | packages |
| 000005 | payment_intents, payments |
| 000006 | entitlements, session_bindings |
| 000007 | agents, wallet_ledger, voucher_batches, vouchers |
| 000008 | expense_ledger, notification_logs, outbox, portal_rate_counters |
| 000009 | FreeRADIUS nas, radcheck, radreply, radusergroup, radacct |
| 000010 | grants for syntropy_app / syntropy_radius roles |

Phase 3–4 may add framed pools table, socket-mode job tables, etc. without rewriting cores.

### 9.3 Rules

1. Never edit applied migrations; add forward migrations.
2. Expensive backfills in separate jobs.
3. Seed data not in production migrate path (use `seed/` or lab compose).
4. FreeRADIUS schema: either this DDL or vendor schema + Syntropy ALTER for `nas.org_id` / `router_id`.

---

## 10. Seed / lab data notes

Use Paystack **test** keys; never production secrets in seeds.

**Minimal lab seed:**

1. Organization `Lab WISP` with default grace_policy.
2. Owner user `owner@lab.syntropy.io` / known password hash.
3. Org membership role `owner`.
4. Site `Main Gate`; router `lab-r1`:
   - `portal_slug = lab-gate`
   - `nas_identifier = nf-lab00000001`
   - `hotspot_login_base_url = http://10.10.0.1/login`
   - `enforcement_mode = radius`
5. Package `1 Hour` hotspot, `price_kobo = 50000`, `duration_sec = 3600`, `rate_limit = 2M/5M`.
6. Paystack credentials test public + secret (encrypted via lab KMS/dev wrap).
7. Org RADIUS secret materialize into `nas` row shortname = nas_identifier.
8. Optional agent phone `2348000000001` PIN `1234` (hash) wallet 1_000_000 kobo.

**Compose lab:** PostgreSQL 16, FreeRADIUS SQL pointing at same DB, WireGuard hub optional stub.

**Idempotent seed:** upsert on natural keys (email, portal_slug, package name).

---

## 11. Retention & privacy (implementation hooks)

| Data | Guidance |
| :--- | :--- |
| MAC / phone | Minimize; retain for restore + abuse rate limits |
| `payments.raw_event` | Truncate PII after N days if needed |
| `audit_logs` | ≥ 1 year SaaS default |
| `radacct` | Rotate/archive by month; acctsync may read recent only |
| Card PANs | Never stored (Paystack only) |

---

## 12. Consistency with domain / OpenAPI

| Domain term | Table |
| :--- | :--- |
| Organization | `organizations` |
| User / OrgMember | `users` / `org_members` |
| Package | `packages` |
| PaymentIntent | `payment_intents` |
| Payment | `payments` |
| Entitlement | `entitlements` |
| SessionBinding | `session_bindings` |
| Agent | `agents` |
| Voucher | `vouchers` |
| Outbox | `outbox` |

OpenAPI money fields map to `*_kobo` BIGINT. Entitlement status enum matches CHECK list including `pending_fulfillment`.

---

## 13. Related documents

| Doc | Role |
| :--- | :--- |
| `docs/domain/2026-08-03-syntropy-domain-model.md` | Aggregates & invariants |
| `docs/design/2026-08-03-syntropy-hld-interface-spec.md` | Interfaces §9, follow-ups §13 |
| `docs/2026-08-01-syntropy-system-redesign.md` | Historical §9 DDL + RADIUS maps |
| `docs/api/openapi-v1.yaml` | HTTP schemas |

---

*End of data model v1.0.0 — Syntropy*
