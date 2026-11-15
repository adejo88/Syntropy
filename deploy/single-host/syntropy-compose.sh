#!/bin/sh
# docker compose for the live release. Installed as /opt/syntropy/bin/syntropy-compose.
#   syntropy-compose ps | logs -f api | --profile tools run --rm provision-admin ...
set -eu
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
exec docker compose -p syntropy \
  --env-file "$ROOT/.env" --env-file "$ROOT/release.env" \
  -f "$ROOT/current/deploy/single-host/docker-compose.yml" "$@"
