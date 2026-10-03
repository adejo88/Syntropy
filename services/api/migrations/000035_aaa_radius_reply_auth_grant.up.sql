-- AAA-01: FreeRADIUS rejects every login when authorize_reply_query cannot read
-- radreply_auth. Migration 000033 created the view and granted it to
-- syntropy_app only; 000024's radius grant loop predates the view, so the
-- radius role had no SELECT and rlm_sql turned the permission error into an
-- Access-Reject for every hotspot user.
--
-- Re-grant the whole radius read set by role prefix (not one hardcoded name),
-- exactly as 000024 does, so an environment that already ran 000024 before the
-- view existed is repaired and a fresh install is covered in one pass.
DO $$
DECLARE
  r record;
BEGIN
  FOR r IN
    SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius'
  LOOP
    EXECUTE format('GRANT SELECT ON radreply_auth TO %I', r.rolname);
    EXECUTE format(
      'GRANT SELECT ON nas, radcheck, radreply, radgroupcheck, radgroupreply, radusergroup TO %I',
      r.rolname);
    EXECUTE format(
      'GRANT SELECT, INSERT, UPDATE ON radacct, radpostauth, nasreload TO %I',
      r.rolname);
  END LOOP;
END $$;
