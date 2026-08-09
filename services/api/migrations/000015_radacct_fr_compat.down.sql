DROP INDEX IF EXISTS radacct_active_session_idx;
DROP TABLE IF EXISTS nasreload;
ALTER TABLE radacct DROP COLUMN IF EXISTS framedipv6address;
ALTER TABLE radacct DROP COLUMN IF EXISTS framedipv6prefix;
ALTER TABLE radacct DROP COLUMN IF EXISTS framedinterfaceid;
ALTER TABLE radacct DROP COLUMN IF EXISTS delegatedipv6prefix;
