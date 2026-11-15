#!/bin/sh
# Prove a backup restores: load it into a scratch database, check the schema
# version and row counts, then drop the scratch database. Never touches the
# live `syntropy` database.
#   /opt/syntropy/bin/syntropy-restore-test [backup.dump]   (default: newest)
set -eu
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
SC="$ROOT/bin/syntropy-compose"
FILE="${1:-$(ls -1t "$ROOT"/backups/syntropy-*.dump | head -n 1)}"
DB=restore_check
[ -s "$FILE" ] || { echo "no backup file" >&2; exit 1; }
psql() { "$SC" exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -qAt "$@"; }
psql -d postgres -c "DROP DATABASE IF EXISTS $DB" -c "CREATE DATABASE $DB"
trap 'psql -d postgres -c "DROP DATABASE IF EXISTS '"$DB"'" >/dev/null 2>&1 || true' EXIT
"$SC" exec -T postgres pg_restore -U postgres -d "$DB" --no-owner --no-privileges --exit-on-error <"$FILE"
echo "restored $(basename "$FILE") into $DB"
echo "schema_migrations: $(psql -d "$DB" -c 'SELECT version, dirty FROM schema_migrations')"
echo "tables: $(psql -d "$DB" -c "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'")"
echo "live vs restored users: $(psql -d syntropy -c 'SELECT count(*) FROM users') / $(psql -d "$DB" -c 'SELECT count(*) FROM users')"
echo "restore test ok (scratch database dropped)"
