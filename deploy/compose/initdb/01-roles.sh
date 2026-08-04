#!/bin/bash
set -euo pipefail
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
  DO \$\$
  BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN
      CREATE ROLE syntropy_migrate LOGIN PASSWORD 'syntropy_migrate_dev';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
      CREATE ROLE syntropy_app LOGIN PASSWORD 'syntropy_app_dev';
    END IF;
  END
  \$\$;

  GRANT ALL PRIVILEGES ON DATABASE syntropy TO syntropy_migrate;
  GRANT CONNECT ON DATABASE syntropy TO syntropy_app;

  \c syntropy

  GRANT ALL ON SCHEMA public TO syntropy_migrate;
  ALTER DEFAULT PRIVILEGES FOR ROLE syntropy_migrate IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO syntropy_app;
  ALTER DEFAULT PRIVILEGES FOR ROLE syntropy_migrate IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO syntropy_app;
  GRANT USAGE ON SCHEMA public TO syntropy_app;
EOSQL
