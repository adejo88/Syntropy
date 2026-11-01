-- Radius site authorization and Accounting-On helpers.
-- syntropy_site_authorize is STABLE and does not write. Shadow unlang logs;
-- it does not reject. These functions are not installed by any earlier migration.
-- radacct has no nasidentifier column; do not add one.

CREATE TABLE radius_client_seen (
    nas_identifier text PRIMARY KEY,
    src            inet NOT NULL,
    seen_at        timestamptz NOT NULL
);

REVOKE ALL ON TABLE radius_client_seen FROM PUBLIC;

CREATE FUNCTION syntropy_site_authorize(p_user text, p_nas text, p_src inet)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM entitlements e
        JOIN routers sold ON sold.id = e.router_id AND sold.org_id = e.org_id
        JOIN routers nasr
          ON nasr.org_id = e.org_id
         AND nasr.site_id = sold.site_id
         AND nasr.nas_identifier = p_nas
         AND nasr.status <> 'disabled'
        JOIN organizations o ON o.id = e.org_id AND o.status = 'active'
        WHERE e.radius_username = p_user
          AND e.status IN ('active', 'grace')
          AND p_nas ~ '^syn-[0-9a-f]{11}$'
          AND (
                host(nasr.wg_allowed_ip) = host(p_src)
                OR (
                    p_src IS DISTINCT FROM host(nasr.wg_allowed_ip)::inet
                    AND EXISTS (
                        SELECT 1 FROM nas catchall
                        WHERE catchall.nasname = '0.0.0.0/0'
                    )
                )
          )
    );
$$;

REVOKE ALL ON FUNCTION syntropy_site_authorize(text, text, inet) FROM PUBLIC;

-- Closes open sessions for entitlements sold on the router whose tunnel
-- address is p_src. Returns true when that router exists, even if no row
-- was open. Does not match radacct.nasipaddress.
CREATE FUNCTION syntropy_accounting_on_specific(p_src inet)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_src IS NULL OR NOT EXISTS (
        SELECT 1
          FROM routers r
         WHERE host(r.wg_allowed_ip) = host(p_src)
           AND r.status <> 'disabled'
    ) THEN
        RETURN false;
    END IF;
    UPDATE radacct ra
       SET acctstoptime = clock_timestamp(),
           acctterminatecause = 'NAS-Reboot'
     WHERE ra.acctstoptime IS NULL
       AND ra.username IN (
            SELECT e.radius_username
              FROM entitlements e
              JOIN routers r
                ON r.id = e.router_id
               AND r.org_id = e.org_id
             WHERE host(r.wg_allowed_ip) = host(p_src)
               AND r.status <> 'disabled'
               AND e.radius_username IS NOT NULL
       );
    RETURN true;
END;
$$;

REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM PUBLIC;

-- Legacy catch-all only. The 11-hex class and the 0.0.0.0/0 row are
-- required. Closes entitlements on that NAS's site, not every row that
-- shares a nasipaddress.
CREATE FUNCTION syntropy_accounting_on_legacy(p_nas text)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_nas IS NULL OR p_nas !~ '^syn-[0-9a-f]{11}$' THEN
        RETURN false;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM nas WHERE nasname = '0.0.0.0/0') THEN
        RETURN false;
    END IF;
    UPDATE radacct ra
       SET acctstoptime = clock_timestamp(),
           acctterminatecause = 'NAS-Reboot'
     WHERE ra.acctstoptime IS NULL
       AND ra.username IN (
            SELECT e.radius_username
              FROM entitlements e
              JOIN routers sold
                ON sold.id = e.router_id
               AND sold.org_id = e.org_id
              JOIN routers nasr
                ON nasr.org_id = e.org_id
               AND nasr.site_id = sold.site_id
               AND nasr.nas_identifier = p_nas
               AND nasr.status <> 'disabled'
             WHERE e.radius_username IS NOT NULL
       );
    RETURN true;
END;
$$;

REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM PUBLIC;

CREATE FUNCTION syntropy_radius_client(src inet)
RETURNS text
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT n.secret
      FROM nas n
      JOIN routers r
        ON r.id = n.router_id
       AND r.org_id IS NOT DISTINCT FROM n.org_id
       AND host(r.wg_allowed_ip) = host(src)
       AND r.status <> 'disabled'
      JOIN organizations o ON o.id = r.org_id AND o.status = 'active'
     WHERE n.nasname = host(src)
       AND n.nasname <> '0.0.0.0/0'
       AND position('/' IN n.nasname) = 0
     LIMIT 1;
$$;

REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM PUBLIC;

CREATE FUNCTION syntropy_coa_secret(p_nasname text)
RETURNS text
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_secret text;
    v_seen timestamptz;
    v_written timestamptz;
BEGIN
    IF p_nasname IS NULL OR p_nasname = '' OR p_nasname = '0.0.0.0/0' OR position('/' IN p_nasname) > 0 THEN
        RETURN NULL;
    END IF;
    SELECT n.secret, s.seen_at
      INTO v_secret, v_seen
      FROM nas n
      JOIN routers r
        ON r.id = n.router_id
       AND r.org_id IS NOT DISTINCT FROM n.org_id
       AND host(r.wg_allowed_ip) = n.nasname
       AND r.status <> 'disabled'
      JOIN organizations o ON o.id = r.org_id AND o.status = 'active'
      JOIN radius_client_seen s
        ON s.nas_identifier = n.shortname
       AND host(s.src) = n.nasname
       AND s.nas_identifier ~ '^syn-[0-9a-f]{11}$'
     WHERE n.nasname = p_nasname
       AND n.shortname ~ '^syn-[0-9a-f]{11}$'
     LIMIT 1;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    -- nas has no created_at. When commit timestamps are on, an observation
    -- from before this nas row was written does not unlock the secret.
    IF current_setting('track_commit_timestamp') = 'on' THEN
        BEGIN
            SELECT pg_xact_commit_timestamp(n.xmin)
              INTO v_written
              FROM nas n
             WHERE n.nasname = p_nasname
             LIMIT 1;
        EXCEPTION WHEN OTHERS THEN
            v_written := NULL;
        END;
        IF v_written IS NOT NULL AND v_seen <= v_written THEN
            RETURN NULL;
        END IF;
    END IF;
    RETURN v_secret;
END;
$$;

REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM PUBLIC;

CREATE FUNCTION syntropy_note_client_seen(p_nas text, p_src inet)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_rows integer;
BEGIN
    IF p_nas IS NULL OR p_src IS NULL OR p_nas !~ '^syn-[0-9a-f]{11}$' THEN
        RETURN false;
    END IF;
    INSERT INTO radius_client_seen (nas_identifier, src, seen_at)
    SELECT n.shortname, p_src, clock_timestamp()
      FROM nas n
     WHERE n.shortname = p_nas
       AND n.nasname = host(p_src)
       AND n.nasname <> '0.0.0.0/0'
       AND position('/' IN n.nasname) = 0
    ON CONFLICT (nas_identifier) DO UPDATE
        SET src = EXCLUDED.src,
            seen_at = EXCLUDED.seen_at;
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN v_rows > 0;
END;
$$;

REVOKE ALL ON FUNCTION syntropy_note_client_seen(text, inet) FROM PUBLIC;

DO $$
DECLARE
    r record;
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN
        ALTER FUNCTION syntropy_site_authorize(text, text, inet) OWNER TO syntropy_migrate;
        ALTER FUNCTION syntropy_accounting_on_specific(inet) OWNER TO syntropy_migrate;
        ALTER FUNCTION syntropy_accounting_on_legacy(text) OWNER TO syntropy_migrate;
        ALTER FUNCTION syntropy_radius_client(inet) OWNER TO syntropy_migrate;
        ALTER FUNCTION syntropy_coa_secret(text) OWNER TO syntropy_migrate;
        ALTER FUNCTION syntropy_note_client_seen(text, inet) OWNER TO syntropy_migrate;
        ALTER TABLE radius_client_seen OWNER TO syntropy_migrate;
    END IF;

    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        REVOKE ALL ON FUNCTION syntropy_site_authorize(text, text, inet) FROM syntropy_app;
        REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM syntropy_app;
        REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM syntropy_app;
        REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM syntropy_app;
        REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM syntropy_app;
        REVOKE ALL ON FUNCTION syntropy_note_client_seen(text, inet) FROM syntropy_app;
        REVOKE ALL ON TABLE radius_client_seen FROM syntropy_app;
    END IF;

    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        REVOKE ALL ON FUNCTION syntropy_site_authorize(text, text, inet) FROM syntropy_worker;
        REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM syntropy_worker;
        REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM syntropy_worker;
        REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM syntropy_worker;
        REVOKE ALL ON FUNCTION syntropy_note_client_seen(text, inet) FROM syntropy_worker;
        REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM syntropy_worker;
        GRANT EXECUTE ON FUNCTION syntropy_coa_secret(text) TO syntropy_worker;
        REVOKE ALL ON TABLE radius_client_seen FROM syntropy_worker;
    END IF;

    FOR r IN
        SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius'
    LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM %I', r.rolname);
        EXECUTE format('REVOKE ALL ON TABLE radius_client_seen FROM %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_site_authorize(text, text, inet) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_radius_client(inet) TO %I', r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_note_client_seen(text, inet) TO %I', r.rolname);
    END LOOP;
END $$;
