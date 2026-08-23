-- simul_count_query: SELECT COUNT(*) FROM radacct WHERE username=? AND acctstoptime IS NULL
-- Existing idx_radacct_session_active (username, acctstoptime) WHERE acctstoptime IS NULL
-- is the correct index. Do NOT add a weaker (acctstoptime)-only duplicate.
COMMENT ON INDEX idx_radacct_session_active IS
    'Active sessions by username; used by FreeRADIUS simul_count_query';

-- Grant to every FreeRADIUS role that exists. The compose stack allows
-- POSTGRES_RADIUS_USER to rename the role (default syntropy_radius), so grant
-- by prefix instead of one hardcoded name (a missing grant here = total AAA outage).
DO $$
DECLARE
  r record;
BEGIN
  FOR r IN
    SELECT rolname FROM pg_roles WHERE rolname ~ '^syntropy[-_]radius'
  LOOP
    EXECUTE format('GRANT SELECT ON nas, radcheck, radreply, radgroupcheck, radgroupreply, radusergroup TO %I', r.rolname);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE ON radacct, radpostauth, nasreload TO %I', r.rolname);
    EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', r.rolname);
  END LOOP;
END $$;
