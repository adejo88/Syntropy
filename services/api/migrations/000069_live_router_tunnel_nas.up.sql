-- Keep the live router authenticating once RADIUS sees tunnel packets from
-- its own address. clients.conf `dynamic_tunnel` (10.0.0.0/24) is more
-- specific than the `syntropy-cgnat` catch-all, so after the DNAT change the
-- router at its WireGuard address is only accepted if syntropy_radius_client()
-- finds a nas row for that host. This migration adds that row for the frozen
-- live router ONLY when:
--   * router bbccb1b3-... exists in org 506a3ec4-..., is not disabled and has
--     a wg_allowed_ip,
--   * no nas row exists yet for that host or that router,
--   * the platform catch-all row (nasname 0.0.0.0/0) exists to copy the
--     secret from. The live router already uses the platform secret, so the
--     shared secret it sends does not change. No secret is in this file.
-- In fresh or lab databases none of that holds and it is a no-op. It is safe
-- to re-run.
DO $$
DECLARE
  v_router  uuid := 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b';
  v_org     uuid := '506a3ec4-2337-492c-9897-8a0d213bace8';
  v_host    text;
  v_ident   text;
  v_secret  text;
BEGIN
  SELECT host(r.wg_allowed_ip), r.nas_identifier
    INTO v_host, v_ident
    FROM routers r
   WHERE r.id = v_router
     AND r.org_id = v_org
     AND r.status <> 'disabled'
     AND r.wg_allowed_ip IS NOT NULL;
  IF v_host IS NULL THEN
    RAISE NOTICE '000065: live router not present here; nothing to do';
    RETURN;
  END IF;

  IF EXISTS (SELECT 1 FROM nas WHERE nasname = v_host OR router_id = v_router) THEN
    RAISE NOTICE '000065: nas row for the live router already exists; left unchanged';
    RETURN;
  END IF;

  SELECT secret INTO v_secret FROM nas WHERE nasname = '0.0.0.0/0' ORDER BY id LIMIT 1;
  IF v_secret IS NULL OR btrim(v_secret) = '' THEN
    RAISE WARNING '000065: no platform catch-all nas row to copy the secret from; live router tunnel row NOT added (run deploy/vps/preflight-multitenant.sh)';
    RETURN;
  END IF;

  INSERT INTO nas (nasname, shortname, type, secret, description, org_id, router_id)
  VALUES (
    v_host,
    CASE WHEN EXISTS (SELECT 1 FROM nas WHERE shortname = v_ident) THEN NULL ELSE v_ident END,
    'other',
    v_secret,
    'live router tunnel client (000065, platform secret)',
    v_org,
    v_router
  );
  RAISE NOTICE '000065: added tunnel nas row for the live router';
END $$;
