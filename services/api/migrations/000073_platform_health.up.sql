-- FR-52: components report their status here; the console reads these rows
-- and never calls RADIUS, routers or the tunnel. A row older than twice its
-- interval is stale.
CREATE TABLE IF NOT EXISTS platform_heartbeats (
    component        text PRIMARY KEY
                     CHECK (component IN ('api', 'worker', 'outbox', 'radius', 'wireguard')),
    status           text NOT NULL CHECK (status IN ('ok', 'degraded', 'down')),
    detail           jsonb NOT NULL DEFAULT '{}'::jsonb,
    interval_seconds int NOT NULL CHECK (interval_seconds BETWEEN 5 AND 3600),
    reported_at      timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE platform_heartbeats ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_heartbeats_platform ON platform_heartbeats;
CREATE POLICY platform_heartbeats_platform ON platform_heartbeats
    USING (current_setting('syntropy.platform_admin', true) = 'on');

CREATE OR REPLACE FUNCTION syntropy_report_heartbeat(p_component text, p_status text, p_detail jsonb, p_interval int)
RETURNS void
LANGUAGE sql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    INSERT INTO platform_heartbeats (component, status, detail, interval_seconds, reported_at)
    VALUES (p_component, p_status, COALESCE(p_detail, '{}'::jsonb), p_interval, now())
    ON CONFLICT (component) DO UPDATE
        SET status = EXCLUDED.status, detail = EXCLUDED.detail,
            interval_seconds = EXCLUDED.interval_seconds, reported_at = now();
$$;

CREATE OR REPLACE FUNCTION platform_health()
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_version bigint;
    v_dirty boolean;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    BEGIN
        EXECUTE 'SELECT version, dirty FROM schema_migrations LIMIT 1' INTO v_version, v_dirty;
    EXCEPTION WHEN undefined_table THEN
        v_version := NULL;
    END;
    RETURN jsonb_build_object(
        'checked_at', now(),
        'db', jsonb_build_object('status', 'ok', 'migration_version', v_version, 'migration_dirty', v_dirty),
        'components', COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'component', h.component,
                'status', CASE WHEN h.reported_at < now() - make_interval(secs => h.interval_seconds * 2) THEN 'stale' ELSE h.status END,
                'reported_status', h.status,
                'detail', h.detail,
                'interval_seconds', h.interval_seconds,
                'reported_at', h.reported_at) ORDER BY h.component)
            FROM platform_heartbeats h), '[]'::jsonb));
END $$;

REVOKE ALL ON FUNCTION syntropy_report_heartbeat(text, text, jsonb, int) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_health() FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_report_heartbeat(text, text, jsonb, int) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION platform_health() TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT EXECUTE ON FUNCTION syntropy_report_heartbeat(text, text, jsonb, int) TO syntropy_worker;
        -- Read-only inputs for the worker's outbox, radius and wireguard rows.
        GRANT SELECT ON outbox, radpostauth, radacct, wg_peers TO syntropy_worker;
    END IF;
END $$;
