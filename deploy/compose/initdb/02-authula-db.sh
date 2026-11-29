#!/bin/sh
# Creates the dedicated Authula database. Safe to run more than once.
# The application database is not modified. The password is not printed.
set -eu

password="${POSTGRES_AUTHULA_PASSWORD:-${AUTHULA_DB_PASSWORD:-}}"
if [ -z "$password" ]; then
  echo "authula database password is required" >&2
  exit 1
fi
case "$password" in
  *[!a-zA-Z0-9_]*|"") echo "authula database password has a refused character" >&2; exit 1 ;;
esac

app_db="${POSTGRES_DB:-syntropy}"
user="${POSTGRES_USER:-postgres}"
if [ -n "${PGHOST:-}" ]; then
  psql_host="-h ${PGHOST}"
else
  psql_host=""
fi

# shellcheck disable=SC2086
psql -v ON_ERROR_STOP=1 $psql_host --username "$user" --dbname postgres \
  -v authula_password="$password" \
  -v app_db="$app_db" <<'SQL'
SELECT format('CREATE ROLE syntropy_authula LOGIN PASSWORD %L', :'authula_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_authula')
\gexec

SELECT format('ALTER ROLE syntropy_authula PASSWORD %L', :'authula_password')
\gexec

SELECT 'CREATE DATABASE syntropy_authula OWNER syntropy_authula'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'syntropy_authula')
\gexec

REVOKE ALL ON DATABASE syntropy_authula FROM PUBLIC;
GRANT CONNECT, TEMPORARY, CREATE ON DATABASE syntropy_authula TO syntropy_authula;
SELECT format('REVOKE ALL ON DATABASE %I FROM syntropy_authula', :'app_db')
\gexec
ALTER DATABASE syntropy_authula SET search_path TO authula;
SQL
