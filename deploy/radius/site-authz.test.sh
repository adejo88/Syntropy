#!/bin/sh
# Static checks for shadow site authorization. No docker, no Access-Reject.
set -eu
cd "$(dirname "$0")"
fail() { echo "FAIL: $*" >&2; exit 1; }

nas=syn-bbccb1b3ad5
bad=syn-bbccb1b3ad51
printf '%s\n' "$nas" | grep -Eq '^syn-[0-9a-f]{11}$' || fail "11-hex class must accept $nas"
if printf '%s\n' "$bad" | grep -Eq '^syn-[0-9a-f]{11}$'; then
  fail "11-hex class must reject $bad"
fi

policy=raddb/policy.d/syntropy-site-authz
[ -f "$policy" ] || fail "missing $policy"
grep -F 'syn-[0-9a-f]{11}' "$policy" >/dev/null || fail "policy must use the 11-hex NAS class"
grep -F '10\.0\.0\.[0-9]+' "$policy" >/dev/null || fail "post-auth must limit the source to 10.0.0.0/24"
grep -q 'syntropy_site_authorize' "$policy" || fail "policy must call syntropy_site_authorize"
grep -q 'syntropy_note_client_seen' "$policy" || fail "policy must call syntropy_note_client_seen"
grep -q 'syntropy_accounting_on_specific' "$policy" || fail "policy must call syntropy_accounting_on_specific"
grep -q 'syntropy_accounting_on_legacy' "$policy" || fail "policy must call syntropy_accounting_on_legacy"
grep -q 'syntropy_reserve_session' "$policy" || fail "authorize must reserve a device slot before Start"
grep -q 'syntropy_reconcile_reservation' "$policy" || fail "Start/Stop must reconcile reservations"
grep -q 'syntropy-site-authz-action' "$policy" || fail "enforce marker missing"
grep -q 'site_authz_would_reject' "$policy" || fail "shadow linelog call missing"
if grep -Eq '^[[:space:]]*reject[[:space:]]*$' "$policy"; then
  fail "shipped policy must not reject"
fi
if grep -q 'INSERT INTO radius_client_seen' "$policy"; then
  fail "syntropy_site_authorize policy must not insert radius_client_seen"
fi
if grep -q 'nasidentifier' "$policy"; then
  fail "policy must not reference radacct.nasidentifier"
fi

linelog=raddb/mods-available/site_authz_would_reject
grep -q 'filename = /dev/stdout' "$linelog" || fail "shadow linelog must write to stdout"
grep -q 'format = "site_authz_would_reject"' "$linelog" || fail "shadow linelog format drifted"
if grep -q 'permissions' "$linelog"; then
  fail "linelog must not chmod its target"
fi

grep -q 'freeradius -XC' docker-entrypoint.sh || fail "entrypoint must run freeradius -XC"
xc_line=$(grep -n 'freeradius -XC' docker-entrypoint.sh | head -1 | cut -d: -f1)
exec_line=$(grep -n '^exec ' docker-entrypoint.sh | head -1 | cut -d: -f1)
[ "$xc_line" -lt "$exec_line" ] || fail "freeradius -XC must run before exec"
grep -q 'undashed syntropy_site_authz' docker-entrypoint.sh \
  || fail "entrypoint must fail when the undashed authorize call is missing"
grep -q 'client syntropy-cgnat loaded' docker-entrypoint.sh \
  || fail "entrypoint must record that syntropy-cgnat stayed loaded"
grep -q '/tmp/syntropy-site-authz' docker-entrypoint.sh \
  || fail "entrypoint must write the site-authz mode file"

grep -q '/tmp/syntropy-site-authz' healthcheck.sh \
  || fail "healthcheck must refresh the site-authz mode file"
if grep -Eq 'wget|curl' healthcheck.sh; then
  fail "healthcheck must stay a process and grant probe"
fi

grep -q 'read_clients = no' raddb/mods-available/sql || fail "read_clients must stay no"
grep -q 'max = 24' raddb/mods-available/sql || fail "SQL pool max must stay 24"
grep -q 'shortname = syntropy-cgnat' raddb/clients.conf || fail "client syntropy-cgnat must stay"
grep -q 'ipaddr = 0.0.0.0/0' raddb/clients.conf || fail "catch-all client must stay"

grep -q 'policy.d/syntropy-site-authz' Dockerfile || fail "image must copy the policy"
grep -q 'site_authz_would_reject' Dockerfile || fail "image must enable the shadow linelog"
if grep -q '127.0.0.1:1812' Dockerfile || grep -q '127.0.0.1:1813' Dockerfile; then
  fail "Dockerfile must not bind auth ports to 127.0.0.1"
fi

grep -q 'SELECT true WHERE false' patch-sql-queries.sh \
  || fail "patch must neutralize accounting-on"

root=../..
for f in \
  "$root/services/api/migrations/000060_radius_functions.up.sql" \
  "$root/services/api/migrations/000060_radius_functions.down.sql"
do
  [ -f "$f" ] || fail "missing $f"
  if grep -Eq '^[[:space:]]*COMMIT[[:space:]]*;?' "$f"; then
    fail "$f must not COMMIT"
  fi
done
if grep -q 'ALTER TABLE radacct' "$root/services/api/migrations/000060_radius_functions.up.sql"; then
  fail "000060 must not alter radacct"
fi
grep -q 'REVOKE ALL ON FUNCTION syntropy_site_authorize' "$root/services/api/migrations/000060_radius_functions.up.sql" \
  || fail "000060 must revoke syntropy_site_authorize from PUBLIC"
grep -q 'REVOKE ALL ON FUNCTION syntropy_radius_client(inet) FROM %I, %I' "$root/deploy/compose/pg-sync-roles.sh" \
  || fail "pg-sync must revoke syntropy_radius_client from worker and app"

# One NAS-Identifier check row per grant: == for router-pinned grants, an
# anchored, quoted =~ alternation of the site's NAS ids for voucher roaming.
n=$(grep -c "'NAS-Identifier'," "$root/services/api/internal/radiuswriter/provision.go")
[ "$n" = 1 ] || fail "ProcessProvision must write one NAS-Identifier row (found $n)"
grep -q 'op, value := "==", nasIdent' "$root/services/api/internal/radiuswriter/provision.go" \
  || fail "ProcessProvision must default to an exact NAS-Identifier == match"
sitenas="$root/services/api/internal/radiuswriter/site_nas.go"
grep -q 'regexp.QuoteMeta' "$sitenas" || fail "site NAS check must quote NAS ids"
grep -qF '"^(" + strings.Join(quoted, "|") + ")$"' "$sitenas" || fail "site NAS check must be anchored"

python3 - "$root/openship.json" <<'PY' || fail "openship radius must stay without readiness and without a loopback publish"
import json, sys
doc = json.load(open(sys.argv[1]))
radius = next(s for s in doc["services"] if s.get("name") == "radius")
if "readiness" in radius:
    sys.exit(1)
ports = radius.get("ports") or []
if ports != ["1812:1812/udp", "1813:1813/udp"]:
    sys.exit(1)
if radius.get("env", {}).get("SYNTROPY_SITE_AUTHZ") != "shadow":
    sys.exit(1)
PY

radius_block=$(awk '
  /^  radius:/ { in_s = 1 }
  in_s && /^  [A-Za-z]/ && !/^  radius:/ { in_s = 0 }
  in_s { print }
' ../compose/docker-compose.openship.yml)
printf '%s\n' "$radius_block" | grep -q 'SYNTROPY_SITE_AUTHZ: "shadow"' \
  || fail "compose radius must set SYNTROPY_SITE_AUTHZ=shadow"
printf '%s\n' "$radius_block" | grep -q '1812:1812/udp' \
  || fail "compose radius auth port drifted"
if printf '%s\n' "$radius_block" | grep -q '127.0.0.1'; then
  fail "compose radius must not publish on 127.0.0.1"
fi
if printf '%s\n' "$radius_block" | grep -q 'readiness'; then
  fail "compose radius must not grow a readiness block"
fi

echo "ok site-authz"
