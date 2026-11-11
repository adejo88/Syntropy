#!/usr/bin/env bash
# Build a synthetic pre-multitenant dump for rehearse-migrations.sh: the
# schema from the last single-tenant main (PRESTACK, default f738ddb, i.e.
# before PR #4 merged), migrated up to VERSION as syntropy_migrate, seeded
# with seed-single-tenant.sql, then pg_dump'ed like deploy/compose/backup.sh.
#
#   ./deploy/vps/rehearsal/make-fixture.sh /tmp/prestack-55.sql.gz          # VERSION=55
#   VERSION=56 ./deploy/vps/rehearsal/make-fixture.sh /tmp/prestack-56.sql.gz  # old audit 000056
#
# Uses a throwaway container that is deleted afterwards. All data is fake.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
OUT="${1:?usage: $0 OUT.sql.gz}"
PRESTACK="${PRESTACK:-f738ddb}"
VERSION="${VERSION:-55}"
NAME="syntropy-fixture-$$"
export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin"
work=$(mktemp -d)
trap 'docker rm -f "$NAME" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

git -C "$ROOT" archive "$PRESTACK" services/api/migrations | tar -x -C "$work"
docker run -d --rm --name "$NAME" -e POSTGRES_PASSWORD="$(openssl rand -hex 16)" -e POSTGRES_DB=syntropy "${PG_IMAGE:-postgres:16-alpine}" >/dev/null
for _ in $(seq 1 60); do docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1 && break; sleep 1; done
sleep 1
sql() { docker exec -i "$NAME" psql -X -q -v ON_ERROR_STOP=1 "$@"; }
sql -U postgres -d syntropy <<'SQL'
CREATE ROLE syntropy_migrate LOGIN;
CREATE ROLE syntropy_app LOGIN;
CREATE ROLE syntropy_radius LOGIN;
GRANT ALL ON SCHEMA public TO syntropy_migrate;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;
SQL
n=0
for f in $(ls "$work"/services/api/migrations/*.up.sql | sort); do
  v=$(basename "$f" | sed 's/_.*//; s/^0*//')
  (( v > VERSION )) && break
  sql -U syntropy_migrate -d syntropy <"$f" >/dev/null
  n=$((n + 1))
done
sql -U syntropy_migrate -d syntropy -c "CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL); INSERT INTO schema_migrations VALUES ($VERSION, false);"
sql -U syntropy_migrate -d syntropy <"$HERE/seed-single-tenant.sql"
docker exec "$NAME" pg_dump -U postgres -d syntropy | gzip -c >"$OUT"
echo "fixture: $n migrations from $PRESTACK, version $VERSION, seeded -> $OUT"
