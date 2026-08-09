#!/bin/sh
# Syntropy Radius — prepare FreeRADIUS SQL config, then exec freeradius.
# Default path: UDP auth/acct (VPS / Compose). Optional TCP via SYNTROPY_RADIUS_ENABLE_TCP=1.
set -eu

SQL_CONF="/etc/raddb/mods-available/sql"
TCP_SITE="/etc/raddb/sites-enabled/syntropy-tcp"

# --- resolve DB settings (env or DATABASE_URL / SYNTROPY_DATABASE_URL) ---
DB_HOST="${SYNTROPY_RADIUS_DB_HOST:-}"
DB_PORT="${SYNTROPY_RADIUS_DB_PORT:-5432}"
DB_NAME="${SYNTROPY_RADIUS_DB_NAME:-}"
DB_USER="${SYNTROPY_RADIUS_DB_USER:-}"
DB_PASS="${SYNTROPY_RADIUS_DB_PASSWORD:-}"

parse_database_url() {
  # postgres://user:pass@host:port/db?sslmode=...
  _url="$1"
  _url="${_url#postgres://}"
  _url="${_url#postgresql://}"
  DB_USER="${_url%%:*}"
  _rest="${_url#*:}"
  DB_PASS="${_rest%%@*}"
  _rest="${_rest#*@}"
  _hostport="${_rest%%/*}"
  DB_NAME="${_rest#*/}"
  DB_NAME="${DB_NAME%%\?*}"
  case "$_hostport" in
    *:*)
      DB_HOST="${_hostport%%:*}"
      DB_PORT="${_hostport#*:}"
      ;;
    *)
      DB_HOST="$_hostport"
      DB_PORT="5432"
      ;;
  esac
}

if [ -z "$DB_HOST" ] || [ -z "$DB_USER" ] || [ -z "$DB_NAME" ]; then
  _dsn="${SYNTROPY_DATABASE_URL:-${DATABASE_URL:-}}"
  if [ -n "$_dsn" ]; then
    parse_database_url "$_dsn"
  fi
fi

DB_HOST="${DB_HOST:-postgres}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-syntropy}"
DB_USER="${DB_USER:-syntropy_app}"
DB_PASS="${DB_PASS:-syntropy_app_dev}"

# Escape sed replacement specials in password
escape_sed() {
  printf '%s' "$1" | sed -e 's/[\\/&|]/\\&/g'
}

DB_HOST_ESC="$(escape_sed "$DB_HOST")"
DB_PORT_ESC="$(escape_sed "$DB_PORT")"
DB_NAME_ESC="$(escape_sed "$DB_NAME")"
DB_USER_ESC="$(escape_sed "$DB_USER")"
DB_PASS_ESC="$(escape_sed "$DB_PASS")"

if [ -w "$SQL_CONF" ] || [ -w "$(dirname "$SQL_CONF")" ]; then
  if sed -i \
    -e "s|@DB_HOST@|${DB_HOST_ESC}|g" \
    -e "s|@DB_PORT@|${DB_PORT_ESC}|g" \
    -e "s|@DB_NAME@|${DB_NAME_ESC}|g" \
    -e "s|@DB_USER@|${DB_USER_ESC}|g" \
    -e "s|@DB_PASS@|${DB_PASS_ESC}|g" \
    "$SQL_CONF" 2>/dev/null; then
    :
  else
    tmp="$(mktemp)"
    sed \
      -e "s|@DB_HOST@|${DB_HOST_ESC}|g" \
      -e "s|@DB_PORT@|${DB_PORT_ESC}|g" \
      -e "s|@DB_NAME@|${DB_NAME_ESC}|g" \
      -e "s|@DB_USER@|${DB_USER_ESC}|g" \
      -e "s|@DB_PASS@|${DB_PASS_ESC}|g" \
      "$SQL_CONF" > "$tmp"
    cat "$tmp" > "$SQL_CONF" 2>/dev/null || {
      echo "syntropy-radius: cannot rewrite $SQL_CONF; using baked defaults if any" >&2
    }
    rm -f "$tmp"
  fi
fi

# Optional TCP listeners (lab only; production VPS uses UDP 1812/1813).
ENABLE_TCP="${SYNTROPY_RADIUS_ENABLE_TCP:-0}"
if [ "$ENABLE_TCP" = "1" ]; then
  cat > "$TCP_SITE" <<'EOF'
# Syntropy — optional TCP RADIUS (set SYNTROPY_RADIUS_ENABLE_TCP=1)
listen {
	type = auth
	ipaddr = *
	port = 1812
	proto = tcp
}

listen {
	type = acct
	ipaddr = *
	port = 1813
	proto = tcp
}
EOF
  echo "syntropy-radius: TCP listeners enabled on 1812/1813" >&2
else
  rm -f "$TCP_SITE"
fi

echo "syntropy-radius: sql host=${DB_HOST} port=${DB_PORT} db=${DB_NAME} user=${DB_USER}" >&2

exec "$@"
