-- Extra FreeRADIUS SQL tables referenced by stock rlm_sql queries

CREATE TABLE IF NOT EXISTS radgroupcheck (
    id              SERIAL PRIMARY KEY,
    groupname       TEXT NOT NULL DEFAULT '',
    attribute       TEXT NOT NULL DEFAULT '',
    op              VARCHAR(2) NOT NULL DEFAULT '==',
    value           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_radgroupcheck_groupname ON radgroupcheck(groupname);

CREATE TABLE IF NOT EXISTS radgroupreply (
    id              SERIAL PRIMARY KEY,
    groupname       TEXT NOT NULL DEFAULT '',
    attribute       TEXT NOT NULL DEFAULT '',
    op              VARCHAR(2) NOT NULL DEFAULT '=',
    value           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_radgroupreply_groupname ON radgroupreply(groupname);

CREATE TABLE IF NOT EXISTS radpostauth (
    id              BIGSERIAL PRIMARY KEY,
    username        TEXT NOT NULL DEFAULT '',
    pass            TEXT NOT NULL DEFAULT '',
    reply           TEXT NOT NULL DEFAULT '',
    authdate        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    class           TEXT
);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
