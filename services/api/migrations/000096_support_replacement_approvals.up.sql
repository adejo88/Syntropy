ALTER TABLE vouchers
    ADD COLUMN IF NOT EXISTS replaces_voucher_id uuid REFERENCES vouchers(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS replaced_by_voucher_id uuid REFERENCES vouchers(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_vouchers_replaces ON vouchers (replaces_voucher_id);
CREATE INDEX IF NOT EXISTS idx_vouchers_replaced_by ON vouchers (replaced_by_voucher_id);

CREATE TABLE support_policy (
    org_id                        uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    credit_time_dual_after_sec    bigint NOT NULL DEFAULT 86400 CHECK (credit_time_dual_after_sec >= 0),
    credit_data_dual_after_bytes  bigint NOT NULL DEFAULT 5368709120 CHECK (credit_data_dual_after_bytes >= 0),
    replacement_dual_approval     boolean NOT NULL DEFAULT false,
    refund_dual_after_kobo        bigint NOT NULL DEFAULT 500000 CHECK (refund_dual_after_kobo >= 0),
    updated_at                    timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE support_approvals (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    case_id         uuid NOT NULL REFERENCES support_cases(id) ON DELETE CASCADE,
    action_id       uuid REFERENCES support_actions(id) ON DELETE SET NULL,
    action_type     text NOT NULL CHECK (action_type IN ('credit', 'replace_voucher', 'refund_request')),
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    reason          text NOT NULL,
    requested_by    uuid REFERENCES users(id) ON DELETE SET NULL,
    decided_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    decided_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_support_approvals_case ON support_approvals (org_id, case_id, status, created_at);

CREATE TABLE support_refund_requests (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    case_id         uuid NOT NULL REFERENCES support_cases(id) ON DELETE CASCADE,
    payment_id      uuid REFERENCES payments(id) ON DELETE SET NULL,
    payment_intent_id uuid REFERENCES payment_intents(id) ON DELETE SET NULL,
    amount_kobo     bigint NOT NULL CHECK (amount_kobo > 0),
    currency        text NOT NULL DEFAULT 'NGN',
    reason          text NOT NULL,
    status          text NOT NULL DEFAULT 'awaiting_provider'
                    CHECK (status IN ('pending_approval', 'awaiting_provider', 'matched', 'rejected')),
    idempotency_key text NOT NULL,
    requested_by    uuid REFERENCES users(id) ON DELETE SET NULL,
    decided_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (org_id, idempotency_key)
);
CREATE INDEX idx_support_refund_requests_case ON support_refund_requests (case_id, created_at);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['support_policy', 'support_approvals', 'support_refund_requests'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY syntropy_org ON %I TO syntropy_app USING (org_id = NULLIF(current_setting(''syntropy.org_id'', true), '''')::uuid) WITH CHECK (org_id = NULLIF(current_setting(''syntropy.org_id'', true), '''')::uuid)', t);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT SELECT, INSERT, UPDATE ON %I TO syntropy_app', t);
        END IF;
    END LOOP;
END $$;
