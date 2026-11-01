#!/usr/bin/env bash
# Rehearse the multitenant upgrade (migrations 000054-000065) on a COPY of a
# database dump, in a throwaway local Postgres container that is deleted at
# the end. Nothing here connects to production.
#
# Usage:
#   ./deploy/vps/rehearse-migrations.sh /path/to/syntropy-YYYYMMDD.sql.gz
#   KEEP=1 ./deploy/vps/rehearse-migrations.sh dump.sql     # keep the container for poking
#   FIX_OLD_AUDIT_56=1 ./deploy/vps/rehearse-migrations.sh dump.sql.gz
#       (only for a dump stuck at the old 000056 audit version: rehearses
#        setting the version back to 55 in the copy before migrating)
#
# Accepts plain SQL (.sql), gzip (.sql.gz) or pg_dump custom format (.dump).
# Steps, in deploy order:
#   1. start postgres:16-alpine, 2. create roles as postgres-roles does
#   (pg-sync-roles.sh, throwaway passwords), 3. restore the dump,
#   4. read-only preflight, 5. migrate as syntropy_migrate exactly like the
#   API (go run ./cmd/migrate), 6. re-sync roles (the post-deploy restart),
#   7. post-upgrade checks (version, worker grants, RLS isolation, live
#   router RADIUS client), 8. delete the container.
# Exit code 0 only if every step passes.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
DUMP="${1:?usage: $0 DUMP_FILE}"
[[ -r "$DUMP" ]] || { echo "cannot read $DUMP" >&2; exit 2; }
IMAGE="${PG_IMAGE:-postgres:16-alpine}"
NAME="syntropy-rehearsal-$$"
LIVE_ROUTER="bbccb1b3-ad51-463b-a6bc-3fec691eb21b"
LIVE_ORG="506a3ec4-2337-492c-9897-8a0d213bace8"
export PATH="$PATH:/usr/local/go/bin:/opt/homebrew/bin:/usr/local/bin"

step() { printf '\n== %s\n' "$*"; }
die() { printf 'REHEARSAL FAILED: %s\n' "$*" >&2; exit 1; }
cleanup() {
  if [[ "${KEEP:-0}" == "1" ]]; then
    echo "KEEP=1: container $NAME left running (docker rm -f $NAME when done)"
  else
    docker rm -f "$NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# Throwaway credentials for the copy only; never printed.
pw() { openssl rand -hex 16; }
SUPER_PW=$(pw); APP_PW=$(pw); MIG_PW=$(pw); RAD_PW=$(pw); WRK_PW=$(pw)

psql_super() { docker exec -i "$NAME" psql -X -q -v ON_ERROR_STOP=1 -U postgres -d syntropy "$@"; }
sync_roles() {
  docker exec -e PGHOST=127.0.0.1 -e PGUSER=postgres -e PGDATABASE=syntropy \
    -e POSTGRES_APP_PASSWORD="$APP_PW" -e POSTGRES_MIGRATE_PASSWORD="$MIG_PW" \
    -e POSTGRES_RADIUS_PASSWORD="$RAD_PW" -e POSTGRES_WORKER_PASSWORD="$WRK_PW" \
    "$NAME" sh /tmp/pg-sync-roles.sh >/dev/null
}

step "1. start throwaway $IMAGE ($NAME)"
docker run -d --rm --name "$NAME" -e POSTGRES_PASSWORD="$SUPER_PW" -e POSTGRES_DB=syntropy \
  -p 127.0.0.1::5432 "$IMAGE" >/dev/null
for _ in $(seq 1 60); do
  docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d syntropy >/dev/null 2>&1 && break
  sleep 1
done
sleep 1
PORT=$(docker port "$NAME" 5432/tcp | head -1 | sed 's/.*://')
[[ -n "$PORT" ]] || die "no published port"

step "2. create roles (pg-sync-roles.sh, as postgres-roles does before the API)"
docker cp "$ROOT/deploy/compose/pg-sync-roles.sh" "$NAME:/tmp/pg-sync-roles.sh"
sync_roles || die "pg-sync-roles.sh failed before restore"

step "3. restore $(basename "$DUMP")"
restore_log=$(mktemp)
case "$DUMP" in
  *.gz) gunzip -c "$DUMP" | docker exec -i "$NAME" psql -X -q -U postgres -d syntropy >"$restore_log" 2>&1 || true ;;
  *.dump) docker exec -i "$NAME" pg_restore -U postgres -d syntropy --no-privileges <"$DUMP" >"$restore_log" 2>&1 || true ;;
  *) docker exec -i "$NAME" psql -X -q -U postgres -d syntropy <"$DUMP" >"$restore_log" 2>&1 || true ;;
esac
errs=$(grep -c 'ERROR' "$restore_log" || true)
# A dump from a DB where these roles/extensions already existed re-creates
# them; those duplicate-object errors are expected on a pre-created copy.
real=$(grep 'ERROR' "$restore_log" | grep -vcE 'already exists' || true)
echo "restore: $errs ERROR lines ($real other than 'already exists')"
if [[ "$real" != "0" ]]; then
  grep 'ERROR' "$restore_log" | grep -vE 'already exists' | head -20
  die "restore had errors"
fi
rm -f "$restore_log"
before=$(psql_super -At -c "SELECT version || ' dirty=' || dirty FROM schema_migrations")
echo "schema before: $before"

if [[ "${FIX_OLD_AUDIT_56:-0}" == "1" ]]; then
  if [[ "$(psql_super -At -c "SELECT version = 56 AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sites_org_id_id_key') FROM schema_migrations")" == "t" ]]; then
    echo "FIX_OLD_AUDIT_56: copy is at the old 000056 audit version; setting it to 55 (copy only)"
    psql_super -c "UPDATE schema_migrations SET version = 55, dirty = false"
  fi
fi

step "4. read-only preflight"
set +e
PSQL="docker exec -i $NAME psql -U postgres -d syntropy" "$ROOT/deploy/vps/preflight-multitenant.sh"
pre_rc=$?
set -e
[[ $pre_rc -eq 0 ]] || die "preflight reported FAIL (fix the dump/data first, see above)"

step "5. migrate as syntropy_migrate (same code path as the API)"
( cd "$ROOT/services/api" &&
  SYNTROPY_DATABASE_MIGRATE_URL="postgres://syntropy_migrate:${MIG_PW}@127.0.0.1:${PORT}/syntropy?sslmode=disable" \
  go run ./cmd/migrate ) || die "migrations failed"

step "6. re-sync roles (restart postgres-roles once after the first deploy)"
sync_roles || die "pg-sync-roles.sh failed after migrate"

step "7. post-upgrade checks"
check() { # check LABEL SQL EXPECTED
  local got; got=$(psql_super -At <<<"$2") || die "$1: query failed"
  if [[ "$got" == "$3" ]]; then echo "PASS  $1"; else echo "FAIL  $1 (got '$got', want '$3')"; POST_FAIL=1; fi
}
POST_FAIL=0
latest=$(ls "$ROOT/services/api/migrations"/*.up.sql | sed 's|.*/||; s/_.*//' | sort | tail -1 | sed 's/^0*//')
check "schema at $latest, clean" "SELECT version || ' ' || dirty FROM schema_migrations" "$latest false"
check "worker can run syntropy_coa_secret" "SELECT has_function_privilege('syntropy_worker','syntropy_coa_secret(text)','execute')" "t"
check "app can run syntropy_wg_ip_taken" "SELECT has_function_privilege('syntropy_app','syntropy_wg_ip_taken(text)','execute')" "t"
check "RLS on routers" "SELECT relrowsecurity FROM pg_class WHERE oid = 'public.routers'::regclass" "t"
orgs=$(psql_super -At -c "SELECT count(*) FROM organizations")
routers=$(psql_super -At -c "SELECT count(*) FROM routers")
vouchers=$(psql_super -At -c "SELECT count(*) FROM vouchers")
echo "data: $orgs orgs, $routers routers, $vouchers vouchers"
if [[ "$(psql_super -At -c "SELECT count(*) FROM routers WHERE id = '$LIVE_ROUTER'")" == "1" ]]; then
  check "live org sees its routers as syntropy_app" \
    "BEGIN; SET LOCAL ROLE syntropy_app; SELECT set_config('syntropy.org_id', '$LIVE_ORG', true) IS NOT NULL AND (SELECT count(*) FROM routers) = $routers; ROLLBACK" "t"
  check "another org sees none of them" \
    "BEGIN; SET LOCAL ROLE syntropy_app; SELECT set_config('syntropy.org_id', gen_random_uuid()::text, true) IS NOT NULL AND (SELECT count(*) FROM routers) = 0; ROLLBACK" "t"
  host=$(psql_super -At -c "SELECT host(wg_allowed_ip) FROM routers WHERE id = '$LIVE_ROUTER'")
  check "live router $host has a RADIUS tunnel client (000065)" \
    "SELECT syntropy_radius_client('$host'::inet) IS NOT NULL" "t"
  check "tunnel client secret equals the platform catch-all secret" \
    "SELECT syntropy_radius_client('$host'::inet) = (SELECT secret FROM nas WHERE nasname = '0.0.0.0/0' LIMIT 1)" "t"
  check "address check sees the live router's tunnel IP as taken" \
    "SELECT syntropy_wg_ip_taken('$host')" "t"
fi
[[ $POST_FAIL -eq 0 ]] || die "post-upgrade checks failed"

step "8. done: rehearsal PASSED ($before -> $latest)"
