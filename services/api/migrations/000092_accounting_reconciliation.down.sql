-- Roll back the additive checkpoint/event stores without restoring the
-- request-path bulk close that can race a fresh Accounting Start.
DROP FUNCTION IF EXISTS syntropy_accounting_on_specific(inet, text);
DROP FUNCTION IF EXISTS syntropy_accounting_on_legacy(text, text);
DROP FUNCTION IF EXISTS syntropy_accounting_on_specific(inet);
DROP FUNCTION IF EXISTS syntropy_accounting_on_legacy(text);

CREATE FUNCTION syntropy_accounting_on_specific(p_src inet)
RETURNS boolean
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT EXISTS (
        SELECT 1 FROM routers r
        WHERE host(r.wg_allowed_ip) = host(p_src) AND r.status <> 'disabled'
    )
$$;

CREATE FUNCTION syntropy_accounting_on_legacy(p_nas text)
RETURNS boolean
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT p_nas ~ '^syn-[0-9a-f]{11}$'
       AND EXISTS (SELECT 1 FROM nas WHERE nasname = '0.0.0.0/0')
       AND EXISTS (
           SELECT 1 FROM routers r
           WHERE r.nas_identifier = p_nas AND r.status <> 'disabled'
       )
$$;

CREATE FUNCTION syntropy_accounting_on_specific(p_src inet, p_kind text)
RETURNS boolean
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT p_kind IN ('Accounting-On', 'Accounting-Off')
       AND syntropy_accounting_on_specific(p_src)
$$;

CREATE FUNCTION syntropy_accounting_on_legacy(p_nas text, p_kind text)
RETURNS boolean
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT p_kind IN ('Accounting-On', 'Accounting-Off')
       AND syntropy_accounting_on_legacy(p_nas)
$$;

REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text, text) FROM PUBLIC;

DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius' LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet,text) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text,text) TO %I', r.rolname);
    END LOOP;
END $$;

DROP TABLE IF EXISTS accounting_reconciliation_runs;
DROP TABLE IF EXISTS entitlement_usage_sessions;
DROP TABLE IF EXISTS nas_accounting_events;
