#!/bin/sh
# First platform superadmin on a fresh host. Run on the host as deploy:
#   first-admin.sh ops@example.com ["Syntropy Platform"]
#
# Sign-in always resolves an org membership, and the FR-58 seed only promotes
# an EXISTING account (it never creates users or orgs). So:
#   1. provision-admin creates the operator's own workspace + owner account
#      (same onboarding pipeline as the console; no router, no demo data) with
#      a generated password read from stdin, never argv or env;
#   2. SYNTROPY_PLATFORM_ADMIN_EMAIL is set and the api restarted, so the seed
#      promotes that account to superadmin.
# Credentials land in /opt/syntropy/.admin-creds (mode 600); nothing is printed.
set -eu
umask 077
EMAIL="${1:?usage: first-admin.sh EMAIL [WORKSPACE]}"
ORG="${2:-Syntropy Platform}"
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
SC="$ROOT/bin/syntropy-compose"
case "$EMAIL" in *@*.*) ;; *) echo "invalid email" >&2; exit 1 ;; esac
EMAIL=$(printf '%s' "$EMAIL" | tr 'A-Z' 'a-z')
. "$ROOT/.env" 2>/dev/null || true
# Prefer SYNTROPY_ADMIN_HOSTS (Mode A may be platform.syntropy.com.ng, not admin.).
_admin_host="${SYNTROPY_ADMIN_HOSTS:-admin.${SYNTROPY_BASE_DOMAIN:?SYNTROPY_BASE_DOMAIN missing from .env}}"
_admin_host="${_admin_host%%,*}" # first host if comma-separated
ADMIN_URL="https://${_admin_host}/platform"

q() { # psql -c does not expand :'vars'; feed the statement on stdin.
  printf '%s\n' "$1" | "$SC" exec -T postgres psql -U postgres -d syntropy -qAt -v ON_ERROR_STOP=1 -v email="$EMAIL"
}
exists=$(q "SELECT count(*) FROM users WHERE email = :'email'")
if [ "$exists" = 0 ]; then
  PW=$(openssl rand -base64 30 | tr -d '\n/+=' | cut -c1-24)
  printf '%s\n' "$PW" | "$SC" --profile tools run --rm -T provision-admin \
    -email "$EMAIL" -org "$ORG" -name "Platform Admin" >/dev/null
  printf 'url=%s\nemail=%s\npassword=%s\nworkspace=%s\ncreated=%s\nnote=change the password in the console account page\n' \
    "$ADMIN_URL" "$EMAIL" "$PW" "$ORG" "$(date -Is)" >"$ROOT/.admin-creds"
  chmod 600 "$ROOT/.admin-creds"
  echo "account created; credentials in $ROOT/.admin-creds"
else
  echo "account exists; promoting only"
fi

if grep -q '^SYNTROPY_PLATFORM_ADMIN_EMAIL=' "$ROOT/.env"; then
  sed -i "s|^SYNTROPY_PLATFORM_ADMIN_EMAIL=.*|SYNTROPY_PLATFORM_ADMIN_EMAIL=$EMAIL|" "$ROOT/.env"
else
  echo "SYNTROPY_PLATFORM_ADMIN_EMAIL=$EMAIL" >>"$ROOT/.env"
fi
"$SC" up -d --no-deps --force-recreate --wait api >/dev/null 2>&1
role=$(q "SELECT coalesce(platform_role,'-') FROM users WHERE email = :'email' AND is_platform_admin")
[ -n "$role" ] || { echo "promotion failed; see: syntropy-compose logs api | grep 'platform admin'" >&2; exit 1; }
echo "platform admin: $EMAIL ($role) at $ADMIN_URL"
