#!/bin/sh
# Apply app/migrate role passwords on every compose start (initdb only runs on first volume).
set -eu

APP_USER="${POSTGRES_APP_USER:-syntropy_app}"
MIG_USER="${POSTGRES_MIGRATE_USER:-syntropy_migrate}"
APP_PASSWORD="${POSTGRES_APP_PASSWORD:?POSTGRES_APP_PASSWORD is required}"
MIG_PASSWORD="${POSTGRES_MIGRATE_PASSWORD:?POSTGRES_MIGRATE_PASSWORD is required}"

case "$APP_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_APP_USER" >&2; exit 1 ;;
esac
case "$MIG_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_MIGRATE_USER" >&2; exit 1 ;;
esac

i=0
until pg_isready -h "${PGHOST:-postgres}" -U "${PGUSER:-postgres}" -d "${PGDATABASE:-syntropy}" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 60 ]; then
    echo "postgres not ready" >&2
    exit 1
  fi
  sleep 1
done

psql -v ON_ERROR_STOP=1 \
  -v app_user="$APP_USER" \
  -v mig_user="$MIG_USER" \
  -v app_password="$APP_PASSWORD" \
  -v mig_password="$MIG_PASSWORD" <<'EOSQL'
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'app_user', :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'app_user')
\gexec
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'mig_user', :'mig_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'mig_user')
\gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'app_user', :'app_password')
\gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'mig_user', :'mig_password')
\gexec
SELECT format('GRANT ALL PRIVILEGES ON DATABASE %I TO %I', current_database(), :'mig_user')
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'app_user')
\gexec
SELECT format('GRANT ALL ON SCHEMA public TO %I', :'mig_user')
\gexec
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'app_user')
\gexec
EOSQL
