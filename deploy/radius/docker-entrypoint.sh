#!/bin/sh
# Substitute lab DB settings into FreeRADIUS SQL module, then exec radiusd.
set -eu

SQL_CONF="/etc/raddb/mods-available/sql"

DB_HOST="${SYNTROPY_RADIUS_DB_HOST:-postgres}"
DB_PORT="${SYNTROPY_RADIUS_DB_PORT:-5432}"
DB_NAME="${SYNTROPY_RADIUS_DB_NAME:-syntropy}"
DB_USER="${SYNTROPY_RADIUS_DB_USER:-syntropy_app}"
DB_PASS="${SYNTROPY_RADIUS_DB_PASSWORD:-syntropy_app_dev}"

if [ -w "$SQL_CONF" ] || [ -w "$(dirname "$SQL_CONF")" ]; then
  # Prefer sed in-place when writable (image root build); freerad may only read.
  if sed -i \
    -e "s|@DB_HOST@|${DB_HOST}|g" \
    -e "s|@DB_PORT@|${DB_PORT}|g" \
    -e "s|@DB_NAME@|${DB_NAME}|g" \
    -e "s|@DB_USER@|${DB_USER}|g" \
    -e "s|@DB_PASS@|${DB_PASS}|g" \
    "$SQL_CONF" 2>/dev/null; then
    :
  else
    tmp="$(mktemp)"
    sed \
      -e "s|@DB_HOST@|${DB_HOST}|g" \
      -e "s|@DB_PORT@|${DB_PORT}|g" \
      -e "s|@DB_NAME@|${DB_NAME}|g" \
      -e "s|@DB_USER@|${DB_USER}|g" \
      -e "s|@DB_PASS@|${DB_PASS}|g" \
      "$SQL_CONF" > "$tmp"
    # If we cannot overwrite system path as freerad, write runtime copy and hint.
    cat "$tmp" > "$SQL_CONF" 2>/dev/null || {
      echo "syntropy-radius: cannot rewrite $SQL_CONF; using baked defaults if any" >&2
    }
    rm -f "$tmp"
  fi
fi

exec "$@"
