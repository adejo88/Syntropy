#!/usr/bin/env bash
# Read-only preflight before upgrading a single-tenant Syntropy database to
# the multitenant stack (migrations 000054-000078).
#
# Every SQL statement runs inside BEGIN TRANSACTION READ ONLY ... ROLLBACK,
# so the database cannot be changed by this script. Secrets are never printed:
# only presence, length and equality checks are reported.
#
# Usage:
#   DATABASE_URL=postgres://USER:PASS@HOST:PORT/DB ./deploy/vps/preflight-multitenant.sh [ENV_FILE]
#   PSQL="docker compose exec -T postgres psql -U postgres -d syntropy" ./deploy/vps/preflight-multitenant.sh deploy/compose/.env
#
# Use a superuser or the migrate (table owner) role so RLS cannot hide rows.
# Run it against a restored copy of the production dump first.
# Exit code: 0 = no FAIL, 1 = at least one FAIL.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
ENV_FILE="${1:-}"
MIG_DIR="${MIG_DIR:-$ROOT/services/api/migrations}"
LIVE_ROUTER="bbccb1b3-ad51-463b-a6bc-3fec691eb21b"
LIVE_ORG="506a3ec4-2337-492c-9897-8a0d213bace8"
MIGRATE_ROLE="${POSTGRES_MIGRATE_USER:-syntropy_migrate}"
WORKER_ROLE="${POSTGRES_WORKER_USER:-syntropy_worker}"

if [[ -n "${PSQL:-}" ]]; then
  read -r -a PSQL_CMD <<<"$PSQL"
else
  : "${DATABASE_URL:?set DATABASE_URL or PSQL}"
  PSQL_CMD=(psql "$DATABASE_URL")
fi

FAILS=0 WARNS=0
pass() { printf 'PASS  %s\n' "$*"; }
warn() { printf 'WARN  %s\n' "$*"; WARNS=$((WARNS + 1)); }
fail() { printf 'FAIL  %s\n' "$*"; FAILS=$((FAILS + 1)); }
info() { printf 'INFO  %s\n' "$*"; }

# q SQL -> unaligned, tuples-only output of one read-only statement.
q() {
  printf 'BEGIN TRANSACTION READ ONLY;\n%s;\nROLLBACK;\n' "$1" |
    "${PSQL_CMD[@]}" -X -q -At -v ON_ERROR_STOP=1 -F '|' 2>&1
}

echo "== Syntropy multitenant preflight (read-only) =="
if ! out=$(q "SELECT 1"); then
  echo "cannot connect: $out" >&2
  exit 1
fi

# --- 1. schema_migrations ---------------------------------------------------
if [[ "$(q "SELECT to_regclass('public.schema_migrations') IS NOT NULL")" != "t" ]]; then
  fail "schema_migrations table missing: not a Syntropy database"
else
  IFS='|' read -r ver dirty <<<"$(q "SELECT version, dirty FROM schema_migrations LIMIT 1")"
  has56=$(q "SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sites_org_id_id_key')")
  if [[ "$dirty" == "t" ]]; then
    fail "schema_migrations version $ver is DIRTY: fix the failed migration before upgrading"
  elif [[ -z "$ver" ]]; then
    fail "schema_migrations is empty"
  elif (( ver < 53 )); then
    warn "schema version $ver is older than the pre-multitenant main (53-55); the upgrade will also apply $((ver + 1))-000053"
  elif (( ver <= 55 )); then
    pass "schema version $ver (pre-multitenant); 000056-000078 will apply"
  elif (( ver == 56 )) && [[ "$has56" != "t" ]]; then
    fail "schema version 56 but commerce_org_keys is NOT applied: this is the old 000056 audit migration (now 000063). golang-migrate would skip 000056_commerce_org_keys. After a backup, set the version to 55 (000063 re-drops the FK with IF EXISTS) and re-run this preflight."
  else
    info "schema version $ver: multitenant migrations already (partly) applied"
  fi
fi

# parse56 FILE -> "relation<TAB>label<TAB>query" for each cross-org check in
# 000056, so the preflight runs exactly the queries the migration will run.
parse56() {
  awk '
    /^[[:space:]]*\(.public\.[a-z_]+., .[^,]+., \$q\$[[:space:]]*$/ {
      line = $0
      gsub(/[(),$]/, " ", line); gsub(/q[[:space:]]*$/, "", line)
      n = split(line, p, " ")
      rel = p[1]; label = p[2]; gsub(/\047/, "", rel); gsub(/\047/, "", label)
      body = ""; grab = 1; next
    }
    grab && /\$q\$\)/ { printf "%s\t%s\t%s\n", rel, label, body; grab = 0; next }
    grab { body = body " " $0 }
  ' "$1"
}

# --- 2. cross-org links that would abort 000056 -----------------------------
f56="$MIG_DIR/000056_commerce_org_keys.up.sql"
if [[ ! -f "$f56" ]]; then
  warn "cannot find $f56; cross-org checks skipped"
else
  bad=0 checked=0
  while IFS=$'\t' read -r rel label sql; do
    [[ -z "$rel" ]] && continue
    if [[ "$(q "SELECT to_regclass('$rel') IS NOT NULL")" != "t" ]]; then
      continue
    fi
    checked=$((checked + 1))
    res=$(q "SELECT EXISTS ($sql)") || { warn "cross-org check $label errored: $res"; continue; }
    if [[ "$res" == "t" ]]; then
      fail "cross-org rows in $label: 000056 would abort (fix the data first)"
      bad=$((bad + 1))
    fi
  done < <(parse56 "$f56")
  (( checked == 0 )) && warn "no cross-org checks parsed from $f56"
  (( checked > 0 && bad == 0 )) && pass "no cross-org links ($checked checks from 000056)"
fi

# --- 3. live router and its RADIUS rows -------------------------------------
IFS='|' read -r r_org r_host r_status r_ident <<<"$(q "SELECT org_id, host(wg_allowed_ip), status, nas_identifier FROM routers WHERE id = '$LIVE_ROUTER'")"
if [[ -z "${r_org:-}" ]]; then
  warn "live router $LIVE_ROUTER not found (expected on production; fine on a lab DB)"
else
  [[ "$r_org" == "$LIVE_ORG" ]] && pass "live router belongs to org $LIVE_ORG" || fail "live router is in org $r_org, expected $LIVE_ORG"
  [[ "$r_status" != "disabled" ]] && pass "live router status $r_status" || fail "live router is disabled"
  [[ -n "$r_host" ]] && pass "live router wg_allowed_ip $r_host" || fail "live router has no wg_allowed_ip; tunnel RADIUS cannot match it"
  o_status=$(q "SELECT status FROM organizations WHERE id = '$LIVE_ORG'")
  [[ "$o_status" == "active" ]] && pass "org $LIVE_ORG is active" || fail "org $LIVE_ORG status '$o_status' (syntropy_radius_client requires active)"

  IFS='|' read -r ca_n ca_len ca_md5 <<<"$(q "SELECT count(*), coalesce(max(length(secret)),0), max(md5(secret)) FROM nas WHERE nasname = '0.0.0.0/0'")"
  if [[ "$ca_n" -ge 1 && "$ca_len" -gt 0 ]]; then
    pass "platform catch-all nas row (0.0.0.0/0) present with a secret"
  else
    fail "no platform catch-all nas row (0.0.0.0/0): 000069 cannot copy the secret; start the current API once (EnsurePlatformNAS) or add it in an approved step"
  fi

  if [[ -n "$r_host" ]]; then
    IFS='|' read -r t_n t_len t_md5 t_org <<<"$(q "SELECT count(*), coalesce(max(length(secret)),0), max(md5(secret)), max(org_id::text) FROM nas WHERE nasname = '$r_host' OR router_id = '$LIVE_ROUTER'")"
    if [[ "$t_n" == "0" ]]; then
      if [[ "$ca_n" -ge 1 && "$ca_len" -gt 0 ]]; then
        pass "no tunnel nas row for $r_host yet; migration 000069 will add it with the platform secret"
      else
        fail "no tunnel nas row for $r_host and nothing to copy it from: live router auth breaks once tunnel DNAT is applied"
      fi
    else
      [[ "$t_n" == "1" ]] && pass "tunnel nas row for $r_host exists" || warn "$t_n nas rows match $r_host / live router"
      [[ "$t_org" == "$LIVE_ORG" ]] || fail "tunnel nas row org_id is '$t_org', expected $LIVE_ORG (syntropy_radius_client would not match)"
      if [[ -n "${ca_md5:-}" && "$t_md5" != "$ca_md5" ]]; then
        warn "tunnel nas row secret differs from the catch-all secret: confirm the router is configured with that row's secret before the DNAT switch"
      fi
    fi
  fi
fi

# --- 4. roles and grants -----------------------------------------------------
IFS='|' read -r w_exists w_login <<<"$(q "SELECT count(*), coalesce(bool_or(rolcanlogin), false) FROM pg_roles WHERE rolname = '$WORKER_ROLE'")"
if [[ "$w_exists" == "0" ]]; then
  warn "role $WORKER_ROLE does not exist yet: postgres-roles (pg-sync-roles.sh) must create it BEFORE the API runs migrations"
else
  [[ "$w_login" == "t" ]] && pass "role $WORKER_ROLE exists and can log in" || fail "role $WORKER_ROLE cannot log in"
  if [[ "$(q "SELECT to_regprocedure('syntropy_coa_secret(text)') IS NOT NULL")" == "t" ]]; then
    [[ "$(q "SELECT has_function_privilege('$WORKER_ROLE', 'syntropy_coa_secret(text)', 'execute')")" == "t" ]] \
      && pass "$WORKER_ROLE can execute syntropy_coa_secret(text)" \
      || fail "$WORKER_ROLE cannot execute syntropy_coa_secret(text): restart postgres-roles, then re-check"
  else
    info "syntropy_coa_secret(text) not created yet (pre-upgrade); re-run after deploy to check the worker grant"
  fi
fi
owner=$(q "SELECT tableowner FROM pg_tables WHERE schemaname = 'public' AND tablename = 'routers'")
[[ "$owner" == "$MIGRATE_ROLE" ]] && pass "tables owned by $MIGRATE_ROLE (definer functions bypass RLS as owner)" \
  || warn "routers is owned by '$owner', expected $MIGRATE_ROLE: definer functions owned by the migrate role may not see all rows"

# --- 5. env file -------------------------------------------------------------
if [[ -z "$ENV_FILE" ]]; then
  info "no ENV_FILE given; env checks skipped"
elif [[ ! -r "$ENV_FILE" ]]; then
  fail "cannot read $ENV_FILE"
else
  envget() { { grep -E "^[[:space:]]*$1=" "$ENV_FILE" || true; } | tail -1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'$//"; }
  for k in POSTGRES_SUPERUSER_PASSWORD POSTGRES_APP_PASSWORD POSTGRES_MIGRATE_PASSWORD POSTGRES_RADIUS_PASSWORD \
           POSTGRES_WORKER_PASSWORD SYNTROPY_JWT_ACCESS_SECRET SYNTROPY_JWT_REFRESH_SECRET SYNTROPY_KMS_MASTER_KEY_B64 \
           SYNTROPY_HUB_AGENT_TOKEN SYNTROPY_RADIUS_SECRET SYNTROPY_PUBLIC_HOST SYNTROPY_PUBLIC_API_BASE \
           SYNTROPY_PUBLIC_APP_BASE SYNTROPY_PUBLIC_PORTAL_BASE SYNTROPY_CORS_ORIGINS SYNTROPY_RADIUS_HOST \
           SYNTROPY_WG_HUB_ENDPOINT SYNTROPY_WG_HUB_PUBLIC_KEY \
           POSTGRES_AUTHULA_PASSWORD SYNTROPY_AUTHULA_SECRET SYNTROPY_AUTHULA_ISSUER SYNTROPY_AUTHULA_AUDIENCE; do
    v=$(envget "$k")
    if [[ -z "$v" || "$v" == CHANGE_ME* || "$v" == *CONFIGURE_ME* ]]; then
      fail "env $k is missing or a placeholder"
    fi
  done
  kms=$(envget SYNTROPY_KMS_MASTER_KEY_B64)
  if [[ -n "$kms" ]]; then
    n=$(printf '%s' "$kms" | base64 -d 2>/dev/null | wc -c | tr -d ' ')
    [[ "$n" == "32" ]] && pass "SYNTROPY_KMS_MASTER_KEY_B64 decodes to 32 bytes (keep the existing key; rotating it makes stored credentials unreadable)" \
      || fail "SYNTROPY_KMS_MASTER_KEY_B64 does not decode to 32 bytes"
  fi
  auth_secret=$(envget SYNTROPY_AUTHULA_SECRET)
  if [[ -n "$auth_secret" ]]; then
    n=$(printf '%s' "$auth_secret" | base64 -d 2>/dev/null | wc -c | tr -d ' ')
    [[ "$n" == "32" ]] && pass "SYNTROPY_AUTHULA_SECRET decodes to 32 bytes" \
      || fail "SYNTROPY_AUTHULA_SECRET does not decode to 32 bytes"
  fi
  rs=$(envget SYNTROPY_RADIUS_SECRET)
  if [[ -n "$rs" && -n "${ca_md5:-}" ]]; then
    if command -v md5sum >/dev/null; then m=$(printf '%s' "$rs" | md5sum | cut -d' ' -f1); else m=$(printf '%s' "$rs" | md5 -q); fi
    [[ "$m" == "$ca_md5" ]] && pass "SYNTROPY_RADIUS_SECRET matches the catch-all nas secret" \
      || warn "SYNTROPY_RADIUS_SECRET differs from the catch-all nas secret in the DB (the API rewrites the catch-all on start)"
  fi
  unset kms auth_secret rs m v
  su=$(envget SYNTROPY_ALLOW_SIGNUP)
  [[ -z "$su" || "$su" == 0 || "$su" == false ]] && pass "SYNTROPY_ALLOW_SIGNUP off" || fail "SYNTROPY_ALLOW_SIGNUP is on"
  pb=$(envget SYNTROPY_PLATFORM_BILLING)
  [[ -z "$pb" || "$pb" == 0 || "$pb" == false ]] && pass "SYNTROPY_PLATFORM_BILLING off/unset" || fail "SYNTROPY_PLATFORM_BILLING is on"
  se=$(envget SYNTROPY_ENV)
  [[ -z "$se" || "$se" == production ]] && pass "SYNTROPY_ENV production" || warn "SYNTROPY_ENV is '$se'"
fi

echo "== $FAILS FAIL, $WARNS WARN =="
(( FAILS == 0 ))
