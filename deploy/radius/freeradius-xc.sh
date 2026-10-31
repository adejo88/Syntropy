#!/bin/sh
# Build the radius image and run freeradius -XC. Skip when docker is absent
# unless SYNTROPY_REQUIRE_RADIUS_XC=1. Do not print a successful -XC log.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
cd "$ROOT"

if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then
  if [ "${SYNTROPY_REQUIRE_RADIUS_XC:-}" = "1" ]; then
    echo "docker is required for freeradius -XC" >&2
    exit 1
  fi
  echo "skip freeradius -XC: docker is not available"
  exit 0
fi

suffix=$$
net="syntropy-xc-${suffix}"
pg="syntropy-xc-pg-${suffix}"
fr="syntropy-xc-fr-${suffix}"
enf="syntropy-xc-enf-${suffix}"
neg="syntropy-xc-neg-${suffix}"
db_pass='xc-db-dummy'
radius_secret='xc-radius-dummy'
tmp=$(mktemp -d)

cleanup() {
  docker rm -f "$pg" "$fr" "$enf" "$neg" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT

filter_logs() {
  src=$1
  out=$2
  cp "$src" "$out"
  for s in "$db_pass" "$radius_secret" xc-literal; do
    grep -F -v -e "$s" "$out" > "${out}.next" || true
    mv "${out}.next" "$out"
  done
  grep -E -v -i 'password|secret' "$out" > "${out}.next" || true
  mv "${out}.next" "$out"
}

fail_logs() {
  name=$1
  docker logs "$name" > "$tmp/fail.log" 2>&1 || true
  filter_logs "$tmp/fail.log" "$tmp/fail.filtered"
  cat "$tmp/fail.filtered" >&2
  rm -f "$tmp/fail.log" "$tmp/fail.filtered"
}

docker build -t syntropy-radius-xc:local -f deploy/radius/Dockerfile deploy/radius

docker network create "$net" >/dev/null
docker run -d --name "$pg" --network "$net" \
  -e POSTGRES_PASSWORD="$db_pass" \
  -e POSTGRES_USER=syntropy_radius \
  -e POSTGRES_DB=syntropy \
  postgres:16-alpine >/dev/null

i=0
ready=0
while [ "$i" -lt 40 ]; do
  if docker exec "$pg" pg_isready -U syntropy_radius -d syntropy >/dev/null 2>&1; then
    ready=1
    break
  fi
  i=$((i + 1))
  sleep 1
done
if [ "$ready" != 1 ]; then
  echo "postgres did not become ready for freeradius -XC" >&2
  exit 1
fi

run_radius() {
  mode=$1
  name=$2
  docker run --name "$name" --network "$net" \
    -e SYNTROPY_RADIUS_DB_HOST="$pg" \
    -e SYNTROPY_RADIUS_DB_PORT=5432 \
    -e SYNTROPY_RADIUS_DB_NAME=syntropy \
    -e SYNTROPY_RADIUS_DB_USER=syntropy_radius \
    -e SYNTROPY_RADIUS_DB_PASSWORD="$db_pass" \
    -e SYNTROPY_RADIUS_SECRET="$radius_secret" \
    -e SYNTROPY_SITE_AUTHZ="$mode" \
    syntropy-radius-xc:local \
    freeradius -XC >/dev/null 2>&1
}

if ! run_radius shadow "$fr"; then
  fail_logs "$fr"
  echo "freeradius -XC failed" >&2
  exit 1
fi
docker logs "$fr" > "$tmp/ok.log" 2>&1 || true
for needle in "freeradius -XC ok" "client syntropy-cgnat loaded" "site authz shadow" "dynamic_clients virtual server enabled"; do
  if ! grep -q "$needle" "$tmp/ok.log"; then
    filter_logs "$tmp/ok.log" "$tmp/ok.filtered"
    cat "$tmp/ok.filtered" >&2
    rm -f "$tmp/ok.log" "$tmp/ok.filtered"
    echo "freeradius -XC log missing: $needle" >&2
    exit 1
  fi
done
rm -f "$tmp/ok.log"
echo "freeradius -XC ok"
echo "client syntropy-cgnat loaded"
echo "site authz shadow"
echo "dynamic_clients virtual server enabled"

if ! run_radius enforce "$enf"; then
  fail_logs "$enf"
  echo "freeradius -XC failed in enforce mode" >&2
  exit 1
fi
docker logs "$enf" > "$tmp/enf.log" 2>&1 || true
if ! grep -q "site authz enforce" "$tmp/enf.log"; then
  filter_logs "$tmp/enf.log" "$tmp/enf.filtered"
  cat "$tmp/enf.filtered" >&2
  rm -f "$tmp/enf.log" "$tmp/enf.filtered"
  echo "freeradius -XC log missing: site authz enforce" >&2
  exit 1
fi
rm -f "$tmp/enf.log"
echo "site authz enforce"

set +e
docker run --name "$neg" --network "$net" \
  -e SYNTROPY_RADIUS_DB_HOST="$pg" \
  -e SYNTROPY_RADIUS_DB_PORT=5432 \
  -e SYNTROPY_RADIUS_DB_NAME=syntropy \
  -e SYNTROPY_RADIUS_DB_USER=syntropy_radius \
  -e SYNTROPY_RADIUS_DB_PASSWORD="$db_pass" \
  -e SYNTROPY_RADIUS_SECRET="$radius_secret" \
  -e SYNTROPY_SITE_AUTHZ=shadow \
  --entrypoint sh \
  syntropy-radius-xc:local \
  -c "printf '\nclient syntropy-missing {\n\tipaddr = 192.0.2.1\n\tsecret = xc-literal\n\tdynamic_clients = missing_virtual_server\n}\n' >> /etc/raddb/clients.conf
exec /usr/local/bin/syntropy-radius-entrypoint.sh freeradius -XC" >/dev/null 2>&1
neg_rc=$?
set -e
docker logs "$neg" > "$tmp/neg.log" 2>&1 || true
if [ "$neg_rc" -eq 0 ]; then
  rm -f "$tmp/neg.log"
  echo "missing virtual server did not fail freeradius -XC" >&2
  exit 1
fi
if ! grep -q 'missing_virtual_server' "$tmp/neg.log"; then
  filter_logs "$tmp/neg.log" "$tmp/neg.filtered"
  cat "$tmp/neg.filtered" >&2
  rm -f "$tmp/neg.log" "$tmp/neg.filtered"
  echo "freeradius -XC failure did not mention missing_virtual_server" >&2
  exit 1
fi
rm -f "$tmp/neg.log"
echo "freeradius -XC rejected missing_virtual_server"
