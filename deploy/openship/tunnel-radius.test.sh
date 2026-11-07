#!/bin/sh
# Static checks for tunnel RADIUS DNAT. Do not run ensure-wireguard.
set -eu
cd "$(dirname "$0")"
fail() { echo "FAIL: $*" >&2; exit 1; }
root=$(CDPATH= cd -- ../.. && pwd)
wg=ensure-wireguard.sh
[ -f "$wg" ] || fail "missing $wg"

if grep -E -n 'MASQUERADE|SNAT|--to-source' "$wg"; then
  fail "DNAT rules must not rewrite the source"
fi
if grep -E -n 'route (add|replace)[[:space:]]+default' "$wg"; then
  fail "wireguard namespace must not gain a default route"
fi
grep -q '127.0.0.1' "$wg" || fail "public DNAT path must stay"
grep -q 'route_localnet' "$wg" || fail "public DNAT still uses route_localnet"

script=$(mktemp)
trap 'rm -f "$script"' EXIT
awk '
  found && $0 == "SCRIPT" { exit }
  found { print }
  $0 == "#!/bin/sh" && prev ~ /<<'\''SCRIPT'\''/ { found = 1 }
  { prev = $0 }
' "$wg" > "$script"
grep -q 'Destination NAT for tunnel RADIUS' "$script" \
  || fail "could not extract the tunnel RADIUS script"
sh -n "$script" || fail "tunnel RADIUS script failed sh -n"

for needle in \
  '10.0.0.1/32' \
  '--dport' \
  '1812' \
  '1813' \
  '-j DNAT' \
  '--to-destination' \
  '10.0.0.0/24' \
  'ip route replace 10.0.0.0/24' \
  'getent hosts radius' \
  'getent hosts wireguard'
do
  grep -F -q -e "$needle" "$script" || fail "tunnel script missing $needle"
done
if grep -E -n 'MASQUERADE|SNAT|--to-source|route_localnet|127\.0\.0\.1' "$script"; then
  fail "tunnel script must not use the public loopback path or rewrite the source"
fi
if grep -E -n 'route (add|replace)[[:space:]]+default' "$script"; then
  fail "tunnel script must not add a default route"
fi

policy=$root/deploy/radius/raddb/policy.d/syntropy-site-authz
if grep -Eq '^[[:space:]]*reject[[:space:]]*$' "$policy"; then
  fail "shipped syntropy-site-authz must not reject"
fi

python3 - "$root/openship.json" "$root/deploy/compose/docker-compose.openship.yml" <<'PY' || fail "docker.sock must stay on wireguard-ensure only"
import json, sys
doc = json.load(open(sys.argv[1]))
seen = False
for service in doc["services"]:
    blob = json.dumps(service)
    has = "docker.sock" in blob
    name = service.get("name")
    if name == "wireguard-ensure":
        if not has:
            sys.exit(1)
        seen = True
    elif has:
        sys.exit(1)
    if name in ("api", "admin", "web", "worker", "radius") and has:
        sys.exit(1)
if not seen:
    sys.exit(1)

text = open(sys.argv[2]).read().splitlines()
service = None
found = False
for line in text:
    if line.startswith("  ") and not line.startswith("   ") and line.endswith(":"):
        service = line.strip().rstrip(":")
    if "/var/run/docker.sock" in line:
        if service != "wireguard-ensure":
            sys.exit(1)
        found = True
if not found:
    sys.exit(1)
PY

echo "ok tunnel-radius"
