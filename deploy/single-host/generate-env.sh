#!/usr/bin/env bash
# Create /opt/syntropy/.env and the WireGuard hub keys ON THE HOST.
# Idempotent: existing values are kept, only missing ones are generated.
# Never prints a secret. Run as the deploy user:
#
#   SYNTROPY_BASE_DOMAIN=173-212-201-114.sslip.io SYNTROPY_PUBLIC_IP=173.212.201.114 \
#     ./generate-env.sh
set -euo pipefail
umask 077

ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
ENV_FILE="$ROOT/.env"
WG_DIR="$ROOT/wireguard"
: "${SYNTROPY_BASE_DOMAIN:?set SYNTROPY_BASE_DOMAIN (Mode A defaults: tenant=app.<domain>, admin=admin.<domain>)}"

touch "$ENV_FILE"
chmod 600 "$ENV_FILE"

has() { grep -q "^$1=" "$ENV_FILE"; }
put() { # key value  (only if absent)
  has "$1" || printf '%s=%s\n' "$1" "$2" >>"$ENV_FILE"
}
set_kv() { # key value (replace or add; non-secret settings)
  if has "$1"; then sed -i "s|^$1=.*|$1=$2|" "$ENV_FILE"; else printf '%s=%s\n' "$1" "$2" >>"$ENV_FILE"; fi
}
hex() { openssl rand -hex "$1"; }

set_kv SYNTROPY_BASE_DOMAIN "$SYNTROPY_BASE_DOMAIN"
# Mode A host lists + public URLs (cutover-env.sh switches to Mode B later).
# Existing values are replaced when generate-env is given a new BASE_DOMAIN on first
# wipe/redeploy; cutover-env.sh owns later hostname flips without regenerating secrets.
TENANT_HOSTS="${SYNTROPY_TENANT_HOSTS:-app.$SYNTROPY_BASE_DOMAIN}"
ADMIN_HOSTS="${SYNTROPY_ADMIN_HOSTS:-admin.$SYNTROPY_BASE_DOMAIN}"
APP_BASE="${SYNTROPY_PUBLIC_APP_BASE:-https://app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_TENANT_HOSTS "$TENANT_HOSTS"
set_kv SYNTROPY_ADMIN_HOSTS "$ADMIN_HOSTS"
set_kv SYNTROPY_PUBLIC_APP_BASE "$APP_BASE"
set_kv SYNTROPY_PUBLIC_API_BASE "${SYNTROPY_PUBLIC_API_BASE:-$APP_BASE}"
set_kv SYNTROPY_PUBLIC_PORTAL_BASE "${SYNTROPY_PUBLIC_PORTAL_BASE:-$APP_BASE}"
set_kv SYNTROPY_PUBLIC_HOST "${SYNTROPY_PUBLIC_HOST:-app.$SYNTROPY_BASE_DOMAIN}"
set_kv SYNTROPY_CORS_ORIGINS "${SYNTROPY_CORS_ORIGINS:-$APP_BASE,https://$ADMIN_HOSTS}"
set_kv SYNTROPY_ADMIN_ORIGINS "${SYNTROPY_ADMIN_ORIGINS:-https://$ADMIN_HOSTS}"
set_kv SYNTROPY_WG_ENDPOINT_HOST "${SYNTROPY_WG_ENDPOINT_HOST:-${SYNTROPY_PUBLIC_IP:-app.$SYNTROPY_BASE_DOMAIN}}"
put SYNTROPY_WG_PORT 51820
put SYNTROPY_WG_DIR "$WG_DIR"
put SYNTROPY_WG_PUID "$(id -u)"
put SYNTROPY_WG_PGID "$(id -g)"
put SYNTROPY_KMS_KEY_ID vps/single-host
put POSTGRES_SUPERUSER_PASSWORD "$(hex 32)"
put POSTGRES_APP_PASSWORD "$(hex 32)"
put POSTGRES_MIGRATE_PASSWORD "$(hex 32)"
put POSTGRES_RADIUS_PASSWORD "$(hex 32)"
put POSTGRES_WORKER_PASSWORD "$(hex 32)"
put SYNTROPY_JWT_ACCESS_SECRET "$(hex 48)"
put SYNTROPY_JWT_REFRESH_SECRET "$(hex 48)"
put SYNTROPY_KMS_MASTER_KEY_B64 "$(openssl rand -base64 32 | tr -d '\n')"
put SYNTROPY_RADIUS_SECRET "$(hex 16)"
put SYNTROPY_HUB_AGENT_TOKEN "$(hex 32)"
# Email stays off until a verified Resend domain exists (invite links are
# shown once in the UI instead). Set both to enable.
put SYNTROPY_EMAIL_FROM ""
put RESEND_API_KEY ""

# WireGuard hub keys + wg0.conf (client-mode linuxserver image: it only runs
# wg-quick on this file). /24 address so the subnet route exists without peers.
mkdir -p "$WG_DIR/server" "$WG_DIR/wg_confs"
if [ ! -s "$WG_DIR/server/privatekey-server" ]; then
  wg genkey >"$WG_DIR/server/privatekey-server"
fi
wg pubkey <"$WG_DIR/server/privatekey-server" >"$WG_DIR/server/publickey-server"
chmod 600 "$WG_DIR/server/privatekey-server"
chmod 644 "$WG_DIR/server/publickey-server"
if [ ! -s "$WG_DIR/wg_confs/wg0.conf" ]; then
  {
    echo "[Interface]"
    echo "Address = 10.0.0.1/24"
    echo "ListenPort = 51820"
    echo "PrivateKey = $(cat "$WG_DIR/server/privatekey-server")"
  } >"$WG_DIR/wg_confs/wg0.conf"
  chmod 600 "$WG_DIR/wg_confs/wg0.conf"
fi
set_kv SYNTROPY_WG_HUB_PUBLIC_KEY "$(cat "$WG_DIR/server/publickey-server")"

echo "env ready: $ENV_FILE ($(grep -c '=' "$ENV_FILE") keys, mode $(stat -c %a "$ENV_FILE"))"
