CREATE TABLE support_cases (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    voucher_id          uuid REFERENCES vouchers(id) ON DELETE SET NULL,
    entitlement_id      uuid REFERENCES entitlements(id) ON DELETE SET NULL,
    payment_intent_id   uuid REFERENCES payment_intents(id) ON DELETE SET NULL,
    complaint           text NOT NULL,
    details             text NOT NULL DEFAULT '',
    status              text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'pending', 'resolved')),
    severity            text NOT NULL DEFAULT 'normal' CHECK (severity IN ('low', 'normal', 'high', 'urgent')),
    owner_user_id       uuid REFERENCES users(id) ON DELETE SET NULL,
    reported_at         timestamptz NOT NULL,
    customer_timezone   text NOT NULL DEFAULT 'Africa/Lagos',
    created_by          uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at          timestamptz NOT NULL DEFAULT clock_timestamp(),
    resolved_at         timestamptz,
    resolution          text
);
CREATE INDEX idx_support_cases_org_status ON support_cases (org_id, status, updated_at DESC);
CREATE INDEX idx_support_cases_voucher ON support_cases (voucher_id);
CREATE INDEX idx_support_cases_entitlement ON support_cases (entitlement_id);

CREATE TABLE support_case_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id         uuid NOT NULL REFERENCES support_cases(id) ON DELETE CASCADE,
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    event_type      text NOT NULL,
    reason          text NOT NULL DEFAULT '',
    metadata        jsonb NOT NULL DEFAULT '{}'::jsonb,
    actor_user_id   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_support_case_events_case ON support_case_events (case_id, created_at, id);

CREATE TABLE support_actions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    case_id         uuid REFERENCES support_cases(id) ON DELETE SET NULL,
    action_type     text NOT NULL,
    idempotency_key text NOT NULL,
    result          jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (org_id, action_type, idempotency_key)
);

CREATE TABLE entitlement_service_credits (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    entitlement_id  uuid NOT NULL REFERENCES entitlements(id) ON DELETE CASCADE,
    case_id         uuid REFERENCES support_cases(id) ON DELETE SET NULL,
    kind            text NOT NULL CHECK (kind IN ('time_seconds', 'data_bytes')),
    amount          bigint NOT NULL CHECK (amount > 0),
    reason          text NOT NULL,
    idempotency_key text NOT NULL,
    created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (org_id, idempotency_key)
);
CREATE INDEX idx_entitlement_service_credits_entitlement ON entitlement_service_credits (entitlement_id, created_at);

CREATE OR REPLACE FUNCTION support_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'support evidence and credit entries are append-only';
END;
$$;
CREATE TRIGGER support_case_events_no_mutation
    BEFORE UPDATE OR DELETE ON support_case_events
    FOR EACH ROW EXECUTE FUNCTION support_append_only();

CREATE TRIGGER entitlement_service_credits_no_mutation
    BEFORE UPDATE OR DELETE ON entitlement_service_credits
    FOR EACH ROW EXECUTE FUNCTION support_append_only();

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['support_cases', 'support_case_events', 'support_actions', 'entitlement_service_credits'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY syntropy_org ON %I TO syntropy_app USING (org_id = NULLIF(current_setting(''syntropy.org_id'', true), '''')::uuid) WITH CHECK (org_id = NULLIF(current_setting(''syntropy.org_id'', true), '''')::uuid)', t);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT SELECT, INSERT, UPDATE ON %I TO syntropy_app', t);
        END IF;
    END LOOP;
END $$;
