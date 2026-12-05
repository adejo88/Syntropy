CREATE TABLE authorization_session_reservations (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    entitlement_id      uuid NOT NULL REFERENCES entitlements(id) ON DELETE CASCADE,
    router_id           uuid NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    radius_username     text NOT NULL,
    nas_identifier      text NOT NULL,
    device_mac          macaddr NOT NULL,
    acct_unique_id      text UNIQUE,
    status              text NOT NULL CHECK (status IN ('pending','started','released','expired')),
    reserved_at         timestamptz NOT NULL DEFAULT clock_timestamp(),
    last_seen_at        timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at          timestamptz NOT NULL,
    released_at         timestamptz,
    release_reason      text
);
CREATE UNIQUE INDEX authorization_reservation_active_device
    ON authorization_session_reservations (entitlement_id, device_mac)
    WHERE status IN ('pending','started');
CREATE INDEX authorization_reservation_expiry
    ON authorization_session_reservations (expires_at)
    WHERE status = 'pending';
CREATE INDEX authorization_reservation_entitlement
    ON authorization_session_reservations (entitlement_id, status);

ALTER TABLE authorization_session_reservations ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON authorization_session_reservations TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

CREATE FUNCTION syntropy_reserve_session(p_user text, p_nas text, p_mac text, p_ttl integer)
RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    grant_row record;
    device macaddr;
    allowed integer;
    used integer;
BEGIN
    IF p_ttl < 30 OR p_ttl > 300 OR p_user !~ '^(e|p)_[0-9a-f]{32}$'
       OR p_nas !~ '^syn-[0-9a-f]{11}$' OR NULLIF(btrim(p_mac), '') IS NULL THEN
        RETURN false;
    END IF;
    BEGIN
        device := lower(replace(btrim(p_mac), '-', ':'))::macaddr;
    EXCEPTION WHEN invalid_text_representation THEN
        RETURN false;
    END;

    SELECT e.id, e.org_id, current.id AS router_id,
           GREATEST(COALESCE(NULLIF(e.package_snapshot->>'shared_users', '')::integer, 1), 1) AS device_limit
    INTO grant_row
    FROM entitlements e
    JOIN organizations o ON o.id=e.org_id AND o.status='active'
    JOIN routers current ON current.org_id=e.org_id AND current.nas_identifier=p_nas AND current.status<>'disabled'
    JOIN routers sold ON sold.id=e.router_id AND sold.org_id=e.org_id AND sold.site_id=current.site_id
    WHERE e.radius_username=p_user AND e.status IN ('active','grace') AND e.expires_at>clock_timestamp()
    ORDER BY current.id
    LIMIT 1
    FOR UPDATE OF e;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    allowed := grant_row.device_limit;

    UPDATE authorization_session_reservations
    SET status='expired', released_at=clock_timestamp(), release_reason='authorization_timeout'
    WHERE entitlement_id=grant_row.id AND status='pending' AND expires_at<=clock_timestamp();

    UPDATE authorization_session_reservations r
    SET status='started', last_seen_at=clock_timestamp()
    WHERE r.entitlement_id=grant_row.id AND r.status='pending'
      AND EXISTS (
          SELECT 1 FROM radacct ra
          WHERE ra.username=p_user AND ra.acctstoptime IS NULL
            AND replace(lower(ra.callingstationid), '-', ':')=device::text
      );

    IF EXISTS (
        SELECT 1 FROM radacct ra
        WHERE ra.username=p_user AND ra.acctstoptime IS NULL
          AND replace(lower(ra.callingstationid), '-', ':')=device::text
    ) THEN
        RETURN true;
    END IF;

    UPDATE authorization_session_reservations
    SET status='pending',acct_unique_id=NULL,last_seen_at=clock_timestamp(),
        expires_at=clock_timestamp()+make_interval(secs=>p_ttl),
        nas_identifier=p_nas,release_reason=NULL
    WHERE entitlement_id=grant_row.id AND device_mac=device AND status IN ('pending','started');
    IF FOUND THEN
        RETURN true;
    END IF;

    SELECT
        (SELECT COUNT(*) FROM radacct WHERE username=p_user AND acctstoptime IS NULL)
        + (SELECT COUNT(*) FROM authorization_session_reservations r
           WHERE r.entitlement_id=grant_row.id AND (
             r.status='pending' OR (
               r.status='started' AND NOT EXISTS (
                   SELECT 1 FROM radacct ra
                   WHERE ra.acctuniqueid=r.acct_unique_id AND ra.acctstoptime IS NULL
               )
             )
           ))
    INTO used;
    IF used>=allowed THEN
        RETURN false;
    END IF;

    INSERT INTO authorization_session_reservations (
        org_id,entitlement_id,router_id,radius_username,nas_identifier,device_mac,status,expires_at
    ) VALUES (
        grant_row.org_id,grant_row.id,grant_row.router_id,p_user,p_nas,device,'pending',clock_timestamp()+make_interval(secs=>p_ttl)
    );
    RETURN true;
END;
$$;

CREATE FUNCTION syntropy_reconcile_reservation(
    p_user text, p_nas text, p_kind text, p_unique text, p_mac text
) RETURNS boolean
LANGUAGE plpgsql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE device macaddr;
BEGIN
    IF p_kind NOT IN ('Start','Stop') OR NULLIF(p_unique,'') IS NULL THEN
        RETURN false;
    END IF;
    BEGIN
        device := lower(replace(btrim(p_mac), '-', ':'))::macaddr;
    EXCEPTION WHEN invalid_text_representation THEN
        device := NULL;
    END;
    IF p_kind='Start' THEN
        UPDATE authorization_session_reservations r
        SET status='started',acct_unique_id=p_unique,last_seen_at=clock_timestamp(),release_reason=NULL
        FROM entitlements e
        WHERE e.id=r.entitlement_id AND e.radius_username=p_user
          AND r.status IN ('pending','started')
          AND (device IS NULL OR r.device_mac=device);
    ELSE
        UPDATE authorization_session_reservations r
        SET status='released',released_at=clock_timestamp(),last_seen_at=clock_timestamp(),release_reason='accounting_stop'
        FROM entitlements e
        WHERE e.id=r.entitlement_id AND e.radius_username=p_user
          AND r.status IN ('pending','started')
          AND (r.acct_unique_id=p_unique OR device IS NOT NULL AND r.device_mac=device);
    END IF;
    RETURN true;
END;
$$;

REVOKE ALL ON FUNCTION syntropy_reserve_session(text,text,text,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_reconcile_reservation(text,text,text,text,text) FROM PUBLIC;

DO $$
DECLARE r record;
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='syntropy_app') THEN
        GRANT SELECT ON authorization_session_reservations TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='syntropy_worker') THEN
        GRANT SELECT,INSERT,UPDATE ON authorization_session_reservations TO syntropy_worker;
    END IF;
    FOR r IN SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius' LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_reserve_session(text,text,text,integer) TO %I',r.rolname);
        EXECUTE format('GRANT EXECUTE ON FUNCTION syntropy_reconcile_reservation(text,text,text,text,text) TO %I',r.rolname);
    END LOOP;
END $$;
