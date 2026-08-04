-- Phase 3: agents, wallets, vouchers, expenses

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
CREATE INDEX idx_agents_phone ON agents(phone);

-- Deferred FK for audit_logs.actor_agent_id if column exists without FK
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'audit_logs_actor_agent_fk'
  ) THEN
    ALTER TABLE audit_logs
      ADD CONSTRAINT audit_logs_actor_agent_fk
      FOREIGN KEY (actor_agent_id) REFERENCES agents(id) ON DELETE SET NULL;
  END IF;
EXCEPTION WHEN others THEN
  NULL; -- column may not exist type mismatch
END $$;

CREATE TABLE wallet_ledger (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id                UUID NOT NULL REFERENCES agents(id),
    entry_type              TEXT NOT NULL
                            CHECK (entry_type IN (
                                'topup', 'voucher_issue', 'adjustment', 'reversal'
                            )),
    amount_kobo             BIGINT NOT NULL,
    balance_after_kobo      BIGINT NOT NULL CHECK (balance_after_kobo >= 0),
    idempotency_key         TEXT NOT NULL,
    metadata                JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by_user_id      UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, agent_id, idempotency_key)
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

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
