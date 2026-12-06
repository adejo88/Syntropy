#!/usr/bin/env bash
# Destructive wipe of the Syntropy single-host stack on THIS machine only.
# Preserves: deploy user, Docker engine, UFW, SSH keys, fail2ban.
# Does NOT touch OpenShip / 169.58.144.247 / any other host.
#
#   CONFIRM=WIPE-173.212.201.114 WIPE_SECRETS=1 bash wipe-host.sh
#
# Optional: WIPE_SECRETS=1 also deletes /opt/syntropy/.env, wireguard, releases.
set -euo pipefail

ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
EXPECT_IP="${WIPE_EXPECT_IP:-173.212.201.114}"
: "${CONFIRM:?set CONFIRM=WIPE-$EXPECT_IP (or CONFIRM=WIPE-\$(hostname -s))}"

if [ "$CONFIRM" != "WIPE-$EXPECT_IP" ] && [ "$CONFIRM" != "WIPE-$(hostname -s)" ] && [ "$CONFIRM" != "WIPE-$(hostname)" ]; then
  echo "CONFIRM mismatch: got [$CONFIRM], want WIPE-$EXPECT_IP or WIPE-\$(hostname)" >&2
  exit 1
fi

echo "=== wipe Syntropy on $(hostname) ip-expect=$EXPECT_IP ==="

SC=""
if [ -x "$ROOT/bin/syntropy-compose" ]; then
  SC="$ROOT/bin/syntropy-compose"
fi

if [ -n "$SC" ]; then
  echo "stopping compose project syntropy"
  if [ "$(id -u)" -eq 0 ] && id deploy >/dev/null 2>&1; then
    sudo -u deploy "$SC" down || true
  else
    "$SC" down || true
  fi
else
  echo "syntropy-compose missing; trying docker compose -p syntropy down"
  docker compose -p syntropy down 2>/dev/null || true
fi

# Compose validation can fail mid-wipe (missing release/.env). Always force-stop.
echo "force-removing any remaining syntropy containers"
docker ps -aq --filter name=syntropy | xargs -r docker rm -f || true

echo "removing named volumes"
for v in syntropy-pg syntropy-caddy-data syntropy-caddy-config syntropy-hub-agent-data; do
  docker volume rm -f "$v" 2>/dev/null && echo "removed volume $v" || echo "volume $v absent"
done
docker volume ls -q | grep -E '^syntropy' | xargs -r docker volume rm -f || true

if [ "${WIPE_SECRETS:-0}" = "1" ]; then
  echo "WIPE_SECRETS=1: removing .env, wireguard, releases, admin-creds"
  rm -f "$ROOT/.env" "$ROOT/.admin-creds" "$ROOT/REVISION" "$ROOT/release.env" "$ROOT/deploys.log"
  rm -rf "$ROOT/wireguard" "$ROOT/releases" "$ROOT/current"
  # Keep backups/ by default for forensic copy; delete only if WIPE_BACKUPS=1
  if [ "${WIPE_BACKUPS:-0}" = "1" ]; then
    rm -rf "$ROOT/backups"
  fi
else
  echo "WIPE_SECRETS unset: left $ROOT/.env and wireguard in place"
fi

# Dangling syntropy images (optional)
if [ "${WIPE_IMAGES:-0}" = "1" ]; then
  docker images 'syntropy/*' -q | sort -u | xargs -r docker rmi -f || true
fi

echo
echo "=== empty-host checklist ==="
docker ps -a --format '{{.Names}}' | grep -i syntropy && echo "FAIL: containers remain" || echo "OK: no syntropy containers"
docker volume ls --format '{{.Name}}' | grep -i syntropy && echo "FAIL: volumes remain" || echo "OK: no syntropy volumes"
if [ "${WIPE_SECRETS:-0}" = "1" ]; then
  [ -e "$ROOT/.env" ] && echo "FAIL: .env still present" || echo "OK: .env gone"
  [ -e "$ROOT/wireguard" ] && echo "FAIL: wireguard still present" || echo "OK: wireguard gone"
fi
echo "preserved: deploy user, docker, ufw, ssh — verify manually if needed"
echo "wipe complete"
