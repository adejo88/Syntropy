DROP FUNCTION IF EXISTS syntropy_reserve_session(text,text,text,integer);
DROP FUNCTION IF EXISTS syntropy_reconcile_reservation(text,text,text,text,text);

CREATE FUNCTION syntropy_reserve_session(p_user text, p_nas text, p_mac text, p_ttl integer)
RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$ SELECT p_ttl BETWEEN 30 AND 300
    AND p_user ~ '^(e|p)_[0-9a-f]{32}$'
    AND p_nas ~ '^syn-[0-9a-f]{11}$'
    AND NULLIF(btrim(p_mac),'') IS NOT NULL $$;

CREATE FUNCTION syntropy_reconcile_reservation(
    p_user text, p_nas text, p_kind text, p_unique text, p_mac text
) RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$ SELECT p_kind IN ('Start','Stop') AND NULLIF(p_unique,'') IS NOT NULL $$;

REVOKE ALL ON FUNCTION syntropy_reserve_session(text,text,text,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_reconcile_reservation(text,text,text,text,text) FROM PUBLIC;
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius' LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_reserve_session(text,text,text,integer) TO %I',r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_reconcile_reservation(text,text,text,text,text) TO %I',r.rolname);
    END LOOP;
END $$;

DROP TABLE authorization_session_reservations;
