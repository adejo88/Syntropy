-- Revert only what 000035 added. The read set below already existed from
-- 000024, so undoing this migration must not strip it.
DO $$
DECLARE
  r record;
BEGIN
  FOR r IN
    SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius'
  LOOP
    EXECUTE format('REVOKE SELECT ON radreply_auth FROM %I', r.rolname);
  END LOOP;
END $$;
