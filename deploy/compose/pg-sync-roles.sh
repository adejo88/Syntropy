#!/bin/sh
# Apply app/migrate role passwords on every compose start (initdb only runs on first volume).
set -eu

APP_USER="${POSTGRES_APP_USER:-syntropy_app}"
MIG_USER="${POSTGRES_MIGRATE_USER:-syntropy_migrate}"
RADIUS_USER="${POSTGRES_RADIUS_USER:-syntropy_radius}"
WORKER_USER="${POSTGRES_WORKER_USER:-syntropy_worker}"
APP_PASSWORD="${POSTGRES_APP_PASSWORD:?POSTGRES_APP_PASSWORD is required}"
MIG_PASSWORD="${POSTGRES_MIGRATE_PASSWORD:?POSTGRES_MIGRATE_PASSWORD is required}"
RADIUS_PASSWORD="${POSTGRES_RADIUS_PASSWORD:?POSTGRES_RADIUS_PASSWORD is required}"
WORKER_PASSWORD="${POSTGRES_WORKER_PASSWORD:?POSTGRES_WORKER_PASSWORD is required}"

case "$APP_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_APP_USER" >&2; exit 1 ;;
esac
case "$MIG_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_MIGRATE_USER" >&2; exit 1 ;;
esac
case "$RADIUS_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_RADIUS_USER" >&2; exit 1 ;;
esac
case "$WORKER_USER" in
  *[!a-zA-Z0-9_]* | "" ) echo "invalid POSTGRES_WORKER_USER" >&2; exit 1 ;;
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
  -v radius_user="$RADIUS_USER" \
  -v worker_user="$WORKER_USER" \
  -v app_password="$APP_PASSWORD" \
  -v mig_password="$MIG_PASSWORD" \
  -v radius_password="$RADIUS_PASSWORD" \
  -v worker_password="$WORKER_PASSWORD" <<'EOSQL'
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'app_user', :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'app_user')
\gexec
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'mig_user', :'mig_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'mig_user')
\gexec
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'radius_user', :'radius_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'radius_user')
\gexec
SELECT format('CREATE ROLE %I BYPASSRLS LOGIN PASSWORD %L', :'worker_user', :'worker_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'worker_user')
\gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'app_user', :'app_password')
\gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'mig_user', :'mig_password')
\gexec
SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'radius_user', :'radius_password')
\gexec
SELECT format('ALTER ROLE %I WITH BYPASSRLS LOGIN PASSWORD %L', :'worker_user', :'worker_password')
\gexec
SELECT format('GRANT ALL PRIVILEGES ON DATABASE %I TO %I', current_database(), :'mig_user')
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'app_user')
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'radius_user')
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'worker_user')
\gexec
SELECT format('GRANT ALL ON SCHEMA public TO %I', :'mig_user')
\gexec
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'app_user')
\gexec
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'radius_user')
\gexec
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'worker_user')
\gexec
SELECT format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', :'app_user')
\gexec
SELECT format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', :'worker_user')
\gexec
SELECT format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', :'app_user')
\gexec
SELECT format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', :'worker_user')
\gexec
SELECT format('GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO %I', :'worker_user')
\gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I', :'mig_user', :'app_user')
\gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO %I', :'mig_user', :'app_user')
\gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I', :'mig_user', :'worker_user')
\gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO %I', :'mig_user', :'worker_user')
\gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO %I', :'mig_user', :'worker_user')
\gexec
SELECT format('GRANT SELECT ON nas, radcheck, radreply, radgroupcheck, radgroupreply, radusergroup TO %I', :'radius_user')
WHERE to_regclass('public.radcheck') IS NOT NULL
\gexec
SELECT format('GRANT SELECT, INSERT, UPDATE ON radacct, radpostauth TO %I', :'radius_user')
WHERE to_regclass('public.radacct') IS NOT NULL
\gexec
SELECT format('GRANT SELECT, INSERT, UPDATE ON nasreload TO %I', :'radius_user')
WHERE to_regclass('public.nasreload') IS NOT NULL
\gexec
SELECT format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', :'radius_user')
\gexec
SELECT format('REVOKE SELECT ON TABLE public.nas FROM %I, %I, %I', :'app_user', :'worker_user', :'radius_user')
WHERE to_regclass('public.nas') IS NOT NULL
\gexec
SELECT format('GRANT SELECT (id, nasname, shortname, type, ports, server, community, description, org_id, router_id) ON TABLE public.nas TO %I, %I, %I', :'app_user', :'worker_user', :'radius_user')
WHERE to_regclass('public.nas') IS NOT NULL
\gexec
-- GRANT EXECUTE ON ALL FUNCTIONS above would hand the worker syntropy_radius_client.
-- Put the 000060 split back after that grant. Radius does not get the seen table.
SELECT format('REVOKE ALL ON FUNCTION syntropy_site_authorize(text, text, inet) FROM %I, %I', :'worker_user', :'app_user')
WHERE to_regprocedure('public.syntropy_site_authorize(text, text, inet)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_accounting_on_specific(inet) FROM %I, %I', :'worker_user', :'app_user')
WHERE to_regprocedure('public.syntropy_accounting_on_specific(inet)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_accounting_on_legacy(text) FROM %I, %I', :'worker_user', :'app_user')
WHERE to_regprocedure('public.syntropy_accounting_on_legacy(text)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM %I, %I', :'worker_user', :'app_user')
WHERE to_regprocedure('public.syntropy_radius_client(inet)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_note_client_seen(text, inet) FROM %I, %I', :'worker_user', :'app_user')
WHERE to_regprocedure('public.syntropy_note_client_seen(text, inet)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM %I', :'app_user')
WHERE to_regprocedure('public.syntropy_coa_secret(text)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_coa_secret(text) TO %I', :'worker_user')
WHERE to_regprocedure('public.syntropy_coa_secret(text)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON FUNCTION syntropy_coa_secret(text) FROM %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_coa_secret(text)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_site_authorize(text, text, inet) TO %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_site_authorize(text, text, inet)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_specific(inet) TO %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_accounting_on_specific(inet)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_accounting_on_legacy(text) TO %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_accounting_on_legacy(text)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_radius_client(inet) TO %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_radius_client(inet)') IS NOT NULL
\gexec
SELECT format('GRANT EXECUTE ON FUNCTION syntropy_note_client_seen(text, inet) TO %I', :'radius_user')
WHERE to_regprocedure('public.syntropy_note_client_seen(text, inet)') IS NOT NULL
\gexec
SELECT format('REVOKE ALL ON TABLE public.radius_client_seen FROM %I, %I, %I', :'app_user', :'worker_user', :'radius_user')
WHERE to_regclass('public.radius_client_seen') IS NOT NULL
\gexec
-- Plans are written only by the 000078 SECURITY DEFINER functions.
SELECT format('REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON TABLE public.platform_plans FROM %I, %I, %I', :'app_user', :'worker_user', :'radius_user')
WHERE to_regclass('public.platform_plans') IS NOT NULL
\gexec
SELECT format('GRANT SELECT ON TABLE public.platform_plans TO %I', :'app_user')
WHERE to_regclass('public.platform_plans') IS NOT NULL
\gexec
EOSQL
