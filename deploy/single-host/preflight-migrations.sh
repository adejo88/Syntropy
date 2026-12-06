#!/usr/bin/env bash
# Verify the release contains the migration currently recorded in the database.
# This is applied-version closure, not a contiguous-numbering check: historical
# gaps and legacy migrations without down files are allowed.
set -euo pipefail

REL="${1:?release directory required}"
MIGRATIONS="$REL/services/api/migrations"
[ -d "$MIGRATIONS" ] || { echo "migration directory missing: $MIGRATIONS" >&2; exit 1; }

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is required for migration preflight" >&2
  exit 1
fi

if ! docker inspect -f '{{.State.Running}}' syntropy-postgres-1 2>/dev/null | grep -qx true; then
  echo "migration preflight: no running postgres (fresh host or wiped volumes)"
  exit 0
fi

TABLE=$(docker exec syntropy-postgres-1 psql -U postgres -d syntropy -tAc "SELECT to_regclass('public.schema_migrations')")
if [ -z "$TABLE" ] || [ "$TABLE" = "NULL" ]; then
  echo "migration preflight: fresh database (no schema_migrations yet)"
  exit 0
fi

VERSION=$(docker exec syntropy-postgres-1 psql -U postgres -d syntropy -tAc "SELECT version FROM schema_migrations LIMIT 1")
case "$VERSION" in
  ''|*[!0-9]*) echo "migration preflight: invalid schema version '$VERSION'" >&2; exit 1 ;;
esac

PREFIX=$(printf '%06d' "$VERSION")
shopt -s nullglob
MATCHES=("$MIGRATIONS/${PREFIX}_"*.up.sql)
if [ "${#MATCHES[@]}" -ne 1 ]; then
  echo "migration preflight FAILED: database is at version $VERSION but release has ${#MATCHES[@]} matching up migrations ($PREFIX)" >&2
  exit 1
fi

LATEST=$(find "$MIGRATIONS" -maxdepth 1 -name '*.up.sql' -printf '%f\n' | sort -r | head -n 1 | cut -c1-6)
if [ "$LATEST" -lt "$VERSION" ]; then
  echo "migration preflight FAILED: database version $VERSION is newer than release migration $LATEST" >&2
  exit 1
fi

echo "migration preflight: database version $VERSION is present in release (latest $LATEST)"
