-- Non-disruptive NAS lifecycle events and durable per-session usage checkpoints.

CREATE TABLE nas_accounting_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid REFERENCES organizations(id) ON DELETE SET NULL,
    router_id       uuid REFERENCES routers(id) ON DELETE SET NULL,
    nas_identifier  text NOT NULL,
    src             inet NOT NULL,
    event_type      text NOT NULL CHECK (event_type IN ('Accounting-On', 'Accounting-Off')),
    event_at        timestamptz NOT NULL,
    received_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (nas_identifier, src, event_type, event_at)
);
CREATE INDEX idx_nas_accounting_events_router_received
    ON nas_accounting_events (router_id, received_at DESC);

ALTER TABLE nas_accounting_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON nas_accounting_events TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

CREATE TABLE entitlement_usage_sessions (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    entitlement_id          uuid NOT NULL REFERENCES entitlements(id) ON DELETE CASCADE,
    acct_unique_id          text NOT NULL UNIQUE,
    acct_session_id         text,
    radius_username         text NOT NULL,
    nas_ip_address          inet,
    nas_identifier          text,
    folded_input_octets     bigint NOT NULL DEFAULT 0 CHECK (folded_input_octets >= 0),
    folded_output_octets    bigint NOT NULL DEFAULT 0 CHECK (folded_output_octets >= 0),
    first_observed_at       timestamptz,
    last_observed_at        timestamptz,
    last_folded_at          timestamptz NOT NULL DEFAULT clock_timestamp(),
    first_folded_at         timestamptz,
    close_reason            text,
    reconstructed_start     boolean NOT NULL DEFAULT false,
    counter_regression      boolean NOT NULL DEFAULT false
);
CREATE INDEX idx_entitlement_usage_sessions_entitlement
    ON entitlement_usage_sessions (entitlement_id);

ALTER TABLE entitlement_usage_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON entitlement_usage_sessions TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

CREATE TABLE accounting_reconciliation_runs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid REFERENCES organizations(id) ON DELETE SET NULL,
    entitlement_id      uuid REFERENCES entitlements(id) ON DELETE SET NULL,
    reason              text NOT NULL,
    idempotency_key     text NOT NULL UNIQUE,
    report              jsonb NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT clock_timestamp()
);

ALTER TABLE accounting_reconciliation_runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON accounting_reconciliation_runs TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

-- Record NAS lifecycle evidence. Do not close radacct in the packet path:
-- Accounting-On and a fresh Start can arrive in the same second and commit
-- concurrently. The worker's freshness reconciler closes stale sessions.
CREATE OR REPLACE FUNCTION syntropy_accounting_on_specific(p_src inet, p_kind text)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_kind NOT IN ('Accounting-On', 'Accounting-Off') THEN
        RETURN false;
    END IF;
    INSERT INTO nas_accounting_events (org_id, router_id, nas_identifier, src, event_type, event_at)
    SELECT r.org_id, r.id, r.nas_identifier, p_src, p_kind, clock_timestamp()
    FROM routers r
    WHERE host(r.wg_allowed_ip) = host(p_src)
      AND r.status <> 'disabled'
    ON CONFLICT DO NOTHING;
    RETURN EXISTS (
        SELECT 1 FROM routers r
        WHERE host(r.wg_allowed_ip) = host(p_src) AND r.status <> 'disabled'
    );
END;
$$;

CREATE OR REPLACE FUNCTION syntropy_accounting_on_legacy(p_nas text, p_kind text)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_kind NOT IN ('Accounting-On', 'Accounting-Off')
       OR p_nas IS NULL OR p_nas !~ '^syn-[0-9a-f]{11}$'
       OR NOT EXISTS (SELECT 1 FROM nas WHERE nasname = '0.0.0.0/0') THEN
        RETURN false;
    END IF;
    INSERT INTO nas_accounting_events (org_id, router_id, nas_identifier, src, event_type, event_at)
    SELECT r.org_id, r.id, r.nas_identifier, COALESCE(host(r.wg_allowed_ip)::inet, '0.0.0.0'::inet), p_kind, clock_timestamp()
    FROM routers r
    WHERE r.nas_identifier = p_nas AND r.status <> 'disabled'
    ON CONFLICT DO NOTHING;
    RETURN EXISTS (
        SELECT 1 FROM routers r
        WHERE r.nas_identifier = p_nas AND r.status <> 'disabled'
    );
END;
$$;

-- Backward-compatible signatures retain the new observe-only behavior.
CREATE OR REPLACE FUNCTION syntropy_accounting_on_specific(p_src inet)
RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$ SELECT syntropy_accounting_on_specific(p_src, 'Accounting-On') $$;

CREATE OR REPLACE FUNCTION syntropy_accounting_on_legacy(p_nas text)
RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$ SELECT syntropy_accounting_on_legacy(p_nas, 'Accounting-On') $$;

-- Seed durable checkpoints from every retained stopped session, including rows
-- whose old fold marker was set before a late final Stop arrived.
INSERT INTO entitlement_usage_sessions (
    org_id, entitlement_id, acct_unique_id, acct_session_id, radius_username,
    nas_ip_address, nas_identifier,
    folded_input_octets, folded_output_octets,
    first_observed_at, last_observed_at, last_folded_at, first_folded_at, close_reason
)
SELECT e.org_id, e.id, ra.acctuniqueid, ra.acctsessionid, ra.username,
       ra.nasipaddress, COALESCE((SELECT r.nas_identifier FROM routers r WHERE host(r.wg_allowed_ip) = host(ra.nasipaddress) LIMIT 1), ''),
       GREATEST(COALESCE(ra.acctinputoctets, 0), 0),
       GREATEST(COALESCE(ra.acctoutputoctets, 0), 0),
       ra.acctstarttime, COALESCE(ra.acctupdatetime, ra.acctstoptime, ra.acctstarttime),
       clock_timestamp(), ra.usage_folded_at, ra.acctterminatecause
FROM radacct ra
JOIN entitlements e ON e.radius_username = ra.username
WHERE ra.acctstoptime IS NOT NULL
ON CONFLICT (acct_unique_id) DO NOTHING;

-- Commercial projections are deliberately not changed by the schema migration.
-- `provision-admin accounting reconcile --dry-run` reports retained/raw,
-- checkpoint, and residual totals; an explicit audited apply changes them.

-- Old readers must not fold a migrated row a second time during rollback.
UPDATE radacct
SET usage_folded_at = COALESCE(usage_folded_at, clock_timestamp())
WHERE acctstoptime IS NOT NULL;

REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM PUBLIC;

DO $$
DECLARE r record;
BEGIN
    REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet,text) FROM PUBLIC;
    REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text,text) FROM PUBLIC;
    REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM PUBLIC;
    REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM PUBLIC;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT SELECT ON nas_accounting_events, entitlement_usage_sessions, accounting_reconciliation_runs TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT SELECT, INSERT, UPDATE ON nas_accounting_events, entitlement_usage_sessions TO syntropy_worker;
        GRANT SELECT, INSERT, UPDATE ON accounting_reconciliation_runs TO syntropy_worker;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN
        GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet,text) TO syntropy_migrate;
        GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text,text) TO syntropy_migrate;
    END IF;
    FOR r IN SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius' LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet,text) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text,text) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text) TO %I', r.rolname);
    END LOOP;
END $$;
