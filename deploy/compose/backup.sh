#!/bin/sh
# Gzip pg_dump to BACKUP_DIR (default /var/backups/syntropy). Copy off-box.
set -eu
umask 077
HERE="$(CDPATH= cd -- "$(dirname "$0")" && pwd)"
ENV_FILE="${HERE}/.env"
DIR="${BACKUP_DIR:-/var/backups/syntropy}"
mkdir -p "$DIR"
STAMP=$(date -u +%Y%m%dT%H%M%SZ)-$$
FILE="$DIR/syntropy-${STAMP}.sql.gz"
USER_NAME="${POSTGRES_SUPERUSER:-postgres}"
DB_NAME="${POSTGRES_DB:-syntropy}"
if [ -f "$ENV_FILE" ]; then
  USER_NAME="$(awk -F= '/^POSTGRES_SUPERUSER=/{print $2; exit}' "$ENV_FILE" | tr -d '\r')"
  DB_NAME="$(awk -F= '/^POSTGRES_DB=/{print $2; exit}' "$ENV_FILE" | tr -d '\r')"
  USER_NAME="${USER_NAME:-postgres}"
  DB_NAME="${DB_NAME:-syntropy}"
fi
# Separate stages: POSIX sh has no portable pipefail. A failed pg_dump must
# never publish a gzip file or expire the last known-good backup.
WORK=$(mktemp -d "$DIR/.syntropy-backup.XXXXXX")
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
docker compose -f "${HERE}/docker-compose.yml" --env-file "$ENV_FILE" \
  exec -T postgres pg_dump -U "$USER_NAME" -d "$DB_NAME" > "$WORK/dump.sql"
test -s "$WORK/dump.sql"
gzip -c "$WORK/dump.sql" > "$WORK/dump.sql.gz"
gzip -t "$WORK/dump.sql.gz"
mv "$WORK/dump.sql.gz" "$FILE"
# A separately configured off-host uploader receives the completed file as its
# only argument. No shell evaluation; failed upload also skips retention.
if [ -n "${BACKUP_UPLOAD_COMMAND:-}" ]; then
  "$BACKUP_UPLOAD_COMMAND" "$FILE"
fi
echo "validated backup: $FILE"
find "$DIR" -name 'syntropy-*.sql.gz' -mtime +14 -delete 2>/dev/null || true
