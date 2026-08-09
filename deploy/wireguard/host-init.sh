#!/usr/bin/env bash
# Syntropy host WireGuard hub init (Contabo / Ubuntu VPS)
# Idempotent: safe to re-run.
#
# Usage (as root):
#   sudo bash deploy/wireguard/host-init.sh
#   sudo PUBLIC_HOST=1.2.3.4 bash deploy/wireguard/host-init.sh
#
set -euo pipefail

IFACE="${SYNTROPY_WG_INTERFACE:-wg-syntropy}"
LISTEN_PORT="${SYNTROPY_WG_LISTEN_PORT:-51820}"
# Contabo hub default matches existing VPS (10.0.0.1/24); override if needed
HUB_ADDR="${SYNTROPY_WG_HUB_ADDRESS:-10.0.0.1/24}"
KEY_DIR="${SYNTROPY_WG_KEY_DIR:-/etc/syntropy/wg}"
CONF_DIR="/etc/wireguard"
PRIV_FILE="${KEY_DIR}/hub.key"
PUB_FILE="${KEY_DIR}/hub.pub"
CONF_FILE="${CONF_DIR}/${IFACE}.conf"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "error: run as root (sudo)" >&2
  exit 1
fi

echo "==> Syntropy WireGuard host init (interface=${IFACE} port=${LISTEN_PORT})"

# Install tools if missing
if ! command -v wg >/dev/null 2>&1; then
  echo "==> Installing wireguard-tools"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq wireguard wireguard-tools
fi

# Kernel module (modern Ubuntu usually has it built-in)
modprobe wireguard 2>/dev/null || true

mkdir -p "${KEY_DIR}" "${CONF_DIR}"
chmod 700 "${KEY_DIR}"

if [[ ! -f "${PRIV_FILE}" ]]; then
  echo "==> Generating hub keypair"
  umask 077
  wg genkey | tee "${PRIV_FILE}" | wg pubkey > "${PUB_FILE}"
  chmod 600 "${PRIV_FILE}"
  chmod 644 "${PUB_FILE}"
else
  echo "==> Reusing existing hub key at ${PRIV_FILE}"
  if [[ ! -f "${PUB_FILE}" ]]; then
    wg pubkey < "${PRIV_FILE}" > "${PUB_FILE}"
    chmod 644 "${PUB_FILE}"
  fi
fi

PRIV="$(tr -d '\n' < "${PRIV_FILE}")"
PUB="$(tr -d '\n' < "${PUB_FILE}")"

# Write interface config (peers managed by hub-agent; keep PrivateKey + Address + ListenPort)
cat > "${CONF_FILE}" <<EOF
# Managed by Syntropy host-init. Peers applied by hub-agent when SYNTROPY_WG_APPLY_HOST=1.
[Interface]
Address = ${HUB_ADDR}
ListenPort = ${LISTEN_PORT}
PrivateKey = ${PRIV}
# Optional: save config on wg-quick down
# SaveConfig = false
EOF
chmod 600 "${CONF_FILE}"

# Forwarding for mgmt plane (safe default for hub)
if ! grep -q '^net.ipv4.ip_forward=1' /etc/sysctl.conf 2>/dev/null; then
  echo 'net.ipv4.ip_forward=1' >> /etc/sysctl.conf
fi
sysctl -w net.ipv4.ip_forward=1 >/dev/null

# Bring up
systemctl enable "wg-quick@${IFACE}" >/dev/null 2>&1 || true
if systemctl is-active --quiet "wg-quick@${IFACE}"; then
  systemctl restart "wg-quick@${IFACE}"
else
  systemctl start "wg-quick@${IFACE}" || wg-quick up "${IFACE}"
fi

echo
echo "==> WireGuard hub is up"
wg show "${IFACE}" || true
echo
echo "Export these for Syntropy (Stage 1/2 env):"
echo "  SYNTROPY_WG_INTERFACE=${IFACE}"
echo "  SYNTROPY_WG_HUB_PUBLIC_KEY=${PUB}"
echo "  SYNTROPY_WG_HUB_ENDPOINT=\${PUBLIC_HOST:-YOUR_VPS_IP}:${LISTEN_PORT}"
echo "  SYNTROPY_PUBLIC_HOST=\${PUBLIC_HOST:-YOUR_VPS_IP}"
echo "  SYNTROPY_RADIUS_HOST=\${PUBLIC_HOST:-YOUR_VPS_IP}"
echo
echo "Firewall (ufw example):"
echo "  ufw allow 22/tcp && ufw allow 80/tcp && ufw allow 443/tcp"
echo "  ufw allow ${LISTEN_PORT}/udp && ufw allow 1812/udp && ufw allow 1813/udp && ufw enable"
echo
echo "Private key path (never commit): ${PRIV_FILE}"
echo "Public key file: ${PUB_FILE}"
