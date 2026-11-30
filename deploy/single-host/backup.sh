#!/bin/sh
# Nightly logical backup (pg_dump custom format + role globals) with
# retention. Installed as /opt/syntropy/bin/syntropy-backup, run by
# syntropy-backup.timer as the deploy user. Copy files off-host for real DR.
set -eu
umask 077
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
DIR="${BACKUP_DIR:-$ROOT/backups}"
KEEP_DAYS="${BACKUP_KEEP_DAYS:-14}"
SC="$ROOT/bin/syntropy-compose"
mkdir -p "$DIR"
STAMP=$(date +%Y%m%dT%H%M%S%z)
WORK=$(mktemp -d "$DIR/.work.XXXXXX")
trap 'rm -rf "$WORK"' EXIT HUP INT TERM

"$SC" exec -T postgres pg_dump -U postgres -d syntropy -Fc -Z 6 >"$WORK/db.dump"
"$SC" exec -T postgres pg_dumpall -U postgres --globals-only --no-role-passwords >"$WORK/globals.sql"
test -s "$WORK/db.dump"
# Validate the archive is readable before publishing it.
"$SC" exec -T postgres pg_restore --list <"$WORK/db.dump" >/dev/null
mv "$WORK/db.dump" "$DIR/syntropy-$STAMP.dump"
mv "$WORK/globals.sql" "$DIR/syntropy-$STAMP.globals.sql"
if [ -n "${BACKUP_UPLOAD_COMMAND:-}" ]; then
  "$BACKUP_UPLOAD_COMMAND" "$DIR/syntropy-$STAMP.dump"
fi
find "$DIR" -maxdepth 1 -name 'syntropy-*' -mtime +"$KEEP_DAYS" -delete
echo "backup ok: $DIR/syntropy-$STAMP.dump ($(du -h "$DIR/syntropy-$STAMP.dump" | cut -f1))"
