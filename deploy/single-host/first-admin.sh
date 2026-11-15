#!/bin/sh
# First platform superadmin, the supported way (FR-58): the seed only
# promotes an EXISTING account and issues a one-time /platform/setup link, so
# this creates the bare account (unusable password, pending setup marker),
# points SYNTROPY_PLATFORM_ADMIN_EMAIL at it and restarts the api. The setup
# URL is written to /opt/syntropy/FIRST_ADMIN_SETUP (mode 600), never printed.
# No organization is created. Run on the host as the deploy user:
#   first-admin.sh ops@example.com
set -eu
umask 077
EMAIL="${1:?usage: first-admin.sh EMAIL}"
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
SC="$ROOT/bin/syntropy-compose"
case "$EMAIL" in *@*.*) ;; *) echo "invalid email" >&2; exit 1 ;; esac

"$SC" exec -T postgres psql -U postgres -d syntropy -v ON_ERROR_STOP=1 -qAt -v email="$EMAIL" <<'SQL'
INSERT INTO users (email, password_hash, setup_token_hash)
SELECT lower(:'email'), '!setup-pending', decode('00', 'hex')
WHERE NOT EXISTS (SELECT 1 FROM users WHERE email = lower(:'email'));
SQL

if grep -q '^SYNTROPY_PLATFORM_ADMIN_EMAIL=' "$ROOT/.env"; then
  sed -i "s|^SYNTROPY_PLATFORM_ADMIN_EMAIL=.*|SYNTROPY_PLATFORM_ADMIN_EMAIL=$EMAIL|" "$ROOT/.env"
else
  echo "SYNTROPY_PLATFORM_ADMIN_EMAIL=$EMAIL" >>"$ROOT/.env"
fi
SINCE=$(date -u +%Y-%m-%dT%H:%M:%SZ)
"$SC" up -d --no-deps --force-recreate --wait api >/dev/null
URL=$("$SC" logs --since "$SINCE" --no-log-prefix api 2>/dev/null \
  | grep '"platform admin setup required"' | tail -n 1 \
  | sed -n 's/.*"setup_url":"\([^"]*\)".*/\1/p')
if [ -z "$URL" ]; then
  echo "no setup link issued (account already set up?)" >&2
  exit 1
fi
printf 'email=%s\nsetup_url=%s\nissued=%s\nvalid=24h, re-issued on api restart until used\n' \
  "$EMAIL" "$URL" "$(date -Is)" >"$ROOT/FIRST_ADMIN_SETUP"
chmod 600 "$ROOT/FIRST_ADMIN_SETUP"
echo "setup link written to $ROOT/FIRST_ADMIN_SETUP"
