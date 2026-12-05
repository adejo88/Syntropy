#!/bin/sh
# AAA read-path grant probe.
#
# Why this exists: rlm_sql treats a failed authorize SELECT as an
# Access-Reject. When migration 000033 created the radreply_auth view it
# granted SELECT to syntropy_app only, so the radius role could not read it
# and EVERY hotspot login was rejected (audit AAA-01). Nothing caught it: the
# container was running, the config parsed, and the old healthcheck only asked
# whether the process was alive.
#
# This probe runs the same relations the authorize path reads, as the radius
# role, and fails loudly with the missing object named. `WHERE false` costs no
# rows but still requires SELECT privilege.
set -eu

DB_HOST="${SYNTROPY_RADIUS_DB_HOST:-}"
DB_PORT="${SYNTROPY_RADIUS_DB_PORT:-5432}"
DB_NAME="${SYNTROPY_RADIUS_DB_NAME:-}"
DB_USER="${SYNTROPY_RADIUS_DB_USER:-syntropy_radius}"

# Relations FreeRADIUS must be able to READ during Access-Request.
AAA_READ_RELATIONS="radcheck radreply radreply_auth radusergroup radgroupcheck radgroupreply nas"

probe_sql() {
  for rel in $AAA_READ_RELATIONS; do
    printf 'SELECT 1 FROM %s WHERE false;\n' "$rel"
  done
}

probe_write_sql() {
  cat <<'SQL'
BEGIN;
INSERT INTO radpostauth (username, reply, authdate)
  SELECT 'syntropy-health-probe', 'Probe', NOW() WHERE FALSE;
INSERT INTO radacct (acctsessionid, acctuniqueid, username, acctstarttime)
  SELECT 'syntropy-health-probe', 'syntropy-health-probe', 'syntropy-health-probe', NOW() WHERE FALSE;
UPDATE radacct SET acctupdatetime = NOW() WHERE FALSE;
INSERT INTO nasreload (nasipaddress, reloadtime)
  SELECT '127.0.0.1', NOW() WHERE FALSE
  ON CONFLICT (nasipaddress) DO UPDATE SET reloadtime = EXCLUDED.reloadtime;
ROLLBACK;
SQL
}

if [ "${1:-}" = "--print-write-sql" ]; then
  probe_write_sql
  exit 0
fi
if [ "${1:-}" = "--print-sql" ]; then
  probe_sql
  exit 0
fi

if [ -z "$DB_HOST" ] || [ -z "$DB_NAME" ]; then
  echo "syntropy-radius: AAA grant probe skipped (no database configured)" >&2
  exit 0
fi

if ! command -v psql >/dev/null 2>&1; then
  # Older image without postgresql-client: cannot prove grants, do not claim success.
  echo "syntropy-radius: WARNING psql missing — AAA grant probe cannot run; authorize-path grants are unverified." >&2
  exit 0
fi

out=$(PGPASSWORD="${SYNTROPY_RADIUS_DB_PASSWORD:-}" psql \
  "host=$DB_HOST port=$DB_PORT dbname=$DB_NAME user=$DB_USER connect_timeout=2" \
  -X -q -v ON_ERROR_STOP=1 <<SQL 2>&1
\set ON_ERROR_STOP on
$(probe_sql)
$(probe_write_sql)
SQL
) && rc=0 || rc=$?

if printf '%s' "$out" | grep -qiE 'permission denied|insufficient privilege|42501'; then
  echo "FATAL: syntropy-radius AAA grant probe failed — the radius role ($DB_USER) cannot read the authorize path." >&2
  printf '%s\n' "$out" | grep -iE 'permission denied|insufficient privilege' | sed 's/^/     /' >&2
  echo "Every Access-Request will be rejected (users bounce back to the portal) even though FreeRADIUS is running." >&2
  echo "Fix: run migrations through 000035_aaa_radius_reply_auth_grant, or GRANT SELECT on the relation named above to $DB_USER." >&2
  exit 1
fi

if [ "$rc" -ne 0 ]; then
  # Missing relation / unreachable: the authorize path cannot work either.
  echo "FATAL: syntropy-radius AAA grant probe failed (psql exit $rc):" >&2
  printf '%s\n' "$out" | sed 's/^/     /' >&2
  exit 1
fi

exit 0
