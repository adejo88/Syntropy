-- FreeRADIUS 3.2 PostgreSQL accounting queries expect IPv6 columns.
-- Without them every Accounting-Request fails → no radacct rows, no data quotas, no live sessions.

ALTER TABLE radacct ADD COLUMN IF NOT EXISTS framedipv6address INET;
ALTER TABLE radacct ADD COLUMN IF NOT EXISTS framedipv6prefix INET;
ALTER TABLE radacct ADD COLUMN IF NOT EXISTS framedinterfaceid TEXT;
ALTER TABLE radacct ADD COLUMN IF NOT EXISTS delegatedipv6prefix INET;

-- Optional table referenced by some FreeRADIUS simul / accounting queries
CREATE TABLE IF NOT EXISTS nasreload (
    nasipaddress INET PRIMARY KEY,
    reloadtime   TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS radacct_active_session_idx
  ON radacct (acctuniqueid) WHERE acctstoptime IS NULL;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
