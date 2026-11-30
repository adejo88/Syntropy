#!/bin/sh
# docker compose for the live release. Installed as /opt/syntropy/bin/syntropy-compose.
#   syntropy-compose ps | logs -f api | --profile tools run --rm provision-admin ...
set -eu
ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
# Resolve the symlink: bind-mount sources must be the same strings deploy.sh
# used, or compose sees a config change and recreates containers.
REL=$(readlink -f "$ROOT/current")
exec docker compose -p syntropy \
  --env-file "$ROOT/.env" --env-file "$ROOT/release.env" \
  -f "$REL/deploy/single-host/docker-compose.yml" "$@"
