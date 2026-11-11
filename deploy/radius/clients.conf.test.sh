#!/bin/sh
# CGNAT NAS packets (e.g. 102.92.22.55) are dropped as "unknown client"
# unless clients.conf has a 0.0.0.0/0 catch-all. SQL nas is loaded once at
# start and is empty on a fresh VPS until bootstrap — too late.
set -eu
cd "$(dirname "$0")"
fail() { echo "FAIL: $*" >&2; exit 1; }
f=raddb/clients.conf
[ -f "$f" ] || fail "missing $f"

grep -Eq '^[[:space:]]*secret[[:space:]]*=[[:space:]]*testing123' "$f" && fail "must never ship testing123"

grep -Eq 'ipaddr[[:space:]]*=[[:space:]]*0\.0\.0\.0/0' "$f" \
  || fail "clients.conf must include ipaddr = 0.0.0.0/0 (CGNAT catch-all)"

grep -q 'shortname = syntropy-cgnat' "$f" \
  || fail "catch-all shortname must be syntropy-cgnat"

# BlastRADIUS (CVE-2024-3596) closure: both clients must REQUIRE
# Message-Authenticator (RouterOS >= 7.15 sends it on every Access-Request).
# A revert to = no is a documented per-NAS rollback, never the shipped state.
for c in localhost syntropy-cgnat; do
  awk "/client $c/,/^}/" "$f" | grep -q 'require_message_authenticator = yes' \
    || fail "$c must set require_message_authenticator = yes (BlastRADIUS)"
  awk "/client $c/,/^}/" "$f" | grep -q 'limit_proxy_state = yes' \
    || fail "$c must set limit_proxy_state = yes"
done

grep -c '@RADIUS_SECRET@' "$f" | grep -Eq '^[2-9]$|^[1-9][0-9]' \
  || fail "localhost and catch-all must both use @RADIUS_SECRET@"

# syntropy-cgnat stays the static catch-all, byte for byte. dynamic_tunnel
# is a different client and must not edit this stanza.
got=$(mktemp)
expected=$(mktemp)
dyn=""
trap 'rm -f "$got" "$expected" "$dyn"' EXIT
awk '/^client syntropy-cgnat \{/,/^}/' "$f" > "$got"
{
  printf '%s\n' 'client syntropy-cgnat {'
  printf '\tipaddr = 0.0.0.0/0\n'
  printf '\tsecret = @RADIUS_SECRET@\n'
  printf '\trequire_message_authenticator = yes\n'
  printf '\tlimit_proxy_state = yes\n'
  printf '\tnastype = other\n'
  printf '\tshortname = syntropy-cgnat\n'
  printf '%s\n' '}'
} > "$expected"
cmp -s "$got" "$expected" || fail "syntropy-cgnat stanza changed"

dyn=$(mktemp)
awk '/^client dynamic_tunnel \{/,/^}/' "$f" > "$dyn"
grep -q 'client dynamic_tunnel' "$dyn" || fail "missing client dynamic_tunnel"
for needle in \
  'ipaddr = 10.0.0.0/24' \
  'proto = udp' \
  'dynamic_clients = dynamic_clients' \
  'max_clients = 1024' \
  'require_message_authenticator = yes' \
  'limit_proxy_state = yes'
do
  grep -q "$needle" "$dyn" || fail "dynamic_tunnel missing $needle"
done
grep -Eq '^[[:space:]]*lifetime = 0[[:space:]]*$' "$dyn" \
  || fail "dynamic_tunnel lifetime must be 0"
if grep -q 'secret' "$dyn"; then
  fail "dynamic_tunnel must not carry a static secret"
fi
if grep -q '0.0.0.0/0' "$dyn"; then
  fail "dynamic_tunnel must not be the catch-all"
fi
if grep -q 'testing123' "$dyn"; then
  fail "dynamic_tunnel must not use testing123"
fi

server=raddb/sites-available/dynamic_clients
[ -f "$server" ] || fail "missing $server"
[ -L sites-enabled/dynamic_clients ] || fail "sites-enabled/dynamic_clients must be a link"
grep -q 'syntropy_radius_client' "$server" || fail "virtual server must call syntropy_radius_client"
grep -q 'FreeRADIUS-Client-Secret' "$server" || fail "virtual server must set FreeRADIUS-Client-Secret"
grep -q 'FreeRADIUS-Client-Require-MA' "$server" || fail "virtual server must set Require-MA"
grep -Eq '^[[:space:]]*reject[[:space:]]*$' "$server" || fail "virtual server must reject an empty secret"
if grep -q 'testing123' "$server"; then
  fail "virtual server must not contain testing123"
fi
grep -q 'sites-enabled/dynamic_clients' Dockerfile \
  || fail "image must enable the dynamic_clients virtual server"
grep -q 'missing virtual server' docker-entrypoint.sh \
  || fail "entrypoint must refuse a missing dynamic_clients virtual server"
grep -q 'client syntropy-cgnat missing' docker-entrypoint.sh \
  || fail "entrypoint must still refuse to start without syntropy-cgnat"
grep -q 'freeradius -XC' docker-entrypoint.sh \
  || fail "entrypoint must still run freeradius -XC"

# After entrypoint substitution, no placeholder must remain.
tmp=$(mktemp)
sed -e 's|@RADIUS_SECRET@|aabbccddeeff00112233445566778899|g' "$f" > "$tmp"
grep -q '@RADIUS_SECRET@' "$tmp" && { rm -f "$tmp"; fail "placeholder survived substitution"; }
grep -q 'ipaddr = 0.0.0.0/0' "$tmp" || { rm -f "$tmp"; fail "catch-all lost after substitution"; }
rm -f "$tmp" "$got" "$expected" "$dyn"
trap - EXIT

echo "ok clients.conf"
