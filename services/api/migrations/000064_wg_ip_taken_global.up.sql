-- WireGuard tunnel addresses are one pool across every organization. The
-- allocator runs as syntropy_app, where RLS on wg_peers and routers hides
-- other orgs' rows, so its "taken" check must look past RLS. This definer
-- returns only a boolean for one host address, never a row.
CREATE OR REPLACE FUNCTION syntropy_wg_ip_taken(p_host text)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT EXISTS (SELECT 1 FROM wg_peers WHERE host(allowed_ip) = host(p_host::inet))
      OR EXISTS (SELECT 1 FROM routers WHERE wg_allowed_ip IS NOT NULL AND host(wg_allowed_ip) = host(p_host::inet));
$$;

REVOKE ALL ON FUNCTION syntropy_wg_ip_taken(text) FROM PUBLIC;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT EXECUTE ON FUNCTION syntropy_wg_ip_taken(text) TO syntropy_app;
  END IF;
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
    GRANT EXECUTE ON FUNCTION syntropy_wg_ip_taken(text) TO syntropy_worker;
  END IF;
END $$;
