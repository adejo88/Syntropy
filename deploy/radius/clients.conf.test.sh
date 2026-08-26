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

# Wildcard client must not require MA (RC-4d: yes drops older RouterOS).
awk '/client syntropy-cgnat/,/^}/' "$f" | grep -q 'require_message_authenticator = no' \
  || fail "syntropy-cgnat must set require_message_authenticator = no"

grep -c '@RADIUS_SECRET@' "$f" | grep -Eq '^[2-9]$|^[1-9][0-9]' \
  || fail "localhost and catch-all must both use @RADIUS_SECRET@"

# After entrypoint substitution, no placeholder must remain.
tmp=$(mktemp)
sed -e 's|@RADIUS_SECRET@|aabbccddeeff00112233445566778899|g' "$f" > "$tmp"
grep -q '@RADIUS_SECRET@' "$tmp" && { rm -f "$tmp"; fail "placeholder survived substitution"; }
grep -q 'ipaddr = 0.0.0.0/0' "$tmp" || { rm -f "$tmp"; fail "catch-all lost after substitution"; }
rm -f "$tmp"

echo "ok clients.conf"
