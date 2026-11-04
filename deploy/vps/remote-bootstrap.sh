#!/usr/bin/env bash
# Runs ON the VPS after repo sync. Fresh-VPS complete install (Ubuntu).
# Usage: bash deploy/vps/remote-bootstrap.sh [--no-install-wg] [--no-strict-wg]
set -euo pipefail

# --- Noninteractive apt / needrestart (fixes Ubuntu restart menus) ---
export DEBIAN_FRONTEND=noninteractive
export NEEDRESTART_MODE="${NEEDRESTART_MODE:-a}"
export NEEDRESTART_SUSPEND="${NEEDRESTART_SUSPEND:-1}"
# Some images still open debconf dialogs without this:
export UCF_FORCE_CONFOLD=1

INSTALL_WG=1
STRICT_WG=1
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

for arg in "$@"; do
  case "$arg" in
    --install-wg) INSTALL_WG=1 ;;
    --no-install-wg) INSTALL_WG=0 ;;
    --no-strict-wg) STRICT_WG=0 ;;
  esac
done

log() { echo "==> $*"; }
die() { echo "error: $*" >&2; exit 1; }

# Soften needrestart if present (idempotent)
if [[ -d /etc/needrestart/conf.d ]]; then
  cat > /etc/needrestart/conf.d/syntropy-noninteractive.conf <<'EOF' 2>/dev/null || true
# Syntropy deploy: never block package installs on interactive restart prompts
$nrconf{restart} = 'a';
$nrconf{kernelhints} = 0;
EOF
fi

if [[ "$(id -u)" -ne 0 ]]; then
  die "remote-bootstrap must run as root on the VPS"
fi

# ---------- Base OS (fresh Ubuntu) ----------
install_base() {
  command -v apt-get >/dev/null 2>&1 || return 0
  log "Installing host packages"
  apt-get update -qq
  # Preseed iptables-persistent so it does not prompt
  if command -v debconf-set-selections >/dev/null 2>&1; then
    echo iptables-persistent iptables-persistent/autosave_v4 boolean true | debconf-set-selections
    echo iptables-persistent iptables-persistent/autosave_v6 boolean true | debconf-set-selections
  fi
  apt-get install -y -qq \
    ca-certificates curl wget gnupg apt-transport-https \
    rsync openssl jq \
    iptables iptables-persistent netfilter-persistent \
    wireguard wireguard-tools \
    unattended-upgrades
  timedatectl set-timezone Africa/Lagos 2>/dev/null || true
  if ! grep -q '^net.ipv4.ip_forward=1' /etc/sysctl.conf 2>/dev/null; then
    echo 'net.ipv4.ip_forward=1' >> /etc/sysctl.conf
  fi
  sysctl -w net.ipv4.ip_forward=1 >/dev/null
}

install_base

# ---------- Docker ----------
if ! command -v docker >/dev/null 2>&1; then
  log "Installing Docker Engine (noninteractive)"
  curl -fsSL https://get.docker.com | \
    DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a sh
  systemctl enable --now docker
  sleep 2
fi

if ! docker info >/dev/null 2>&1; then
  systemctl enable --now docker 2>/dev/null || true
  sleep 2
fi
if ! docker info >/dev/null 2>&1; then
  die "docker daemon not running — check: systemctl status docker"
fi
if ! docker compose version >/dev/null 2>&1; then
  log "Installing docker-compose-plugin"
  apt-get install -y -qq docker-compose-plugin || true
fi
if ! docker compose version >/dev/null 2>&1; then
  die "docker compose plugin required (install docker-compose-plugin)"
fi
log "Docker OK: $(docker --version) / $(docker compose version --short 2>/dev/null || echo compose)"

# ---------- Env ----------
ENV_FILE="${SYNTROPY_ENV_FILE:-deploy/compose/.env}"
if [[ ! -f "$ENV_FILE" ]]; then
  die "missing $ENV_FILE — copy deploy/compose/.env.example or deploy/vps/env.example"
fi
chmod 600 "$ENV_FILE" || true
bash deploy/vps/provision-env.sh "$ENV_FILE"

# Safe load of KEY=VALUE .env (supports spaces via quotes; ignores comments/blank).
# Plain `source` breaks on unquoted multi-word values like: auto_https off
load_env_file() {
  local f="$1" line key val
  while IFS= read -r line || [[ -n "$line" ]]; do
    # strip CR, skip blank/comment
    line="${line//$'\r'/}"
    [[ -z "$line" || "$line" =~ ^[[:space:]]*# ]] && continue
    [[ "$line" != *"="* ]] && continue
    key="${line%%=*}"
    val="${line#*=}"
    # trim key
    key="${key#"${key%%[![:space:]]*}"}"
    key="${key%"${key##*[![:space:]]}"}"
    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
    # strip surrounding single/double quotes
    if [[ "$val" =~ ^\"(.*)\"$ ]]; then
      val="${BASH_REMATCH[1]}"
    elif [[ "$val" =~ ^\'(.*)\'$ ]]; then
      val="${BASH_REMATCH[1]}"
    fi
    export "$key=$val"
  done < "$f"
}
load_env_file "$ENV_FILE"

# ---------- WireGuard (native; do not reinstall if present) ----------
detect_wg_iface() {
  local want="${SYNTROPY_WG_INTERFACE:-}"
  if [[ -n "$want" ]] && command -v wg >/dev/null 2>&1 && wg show "$want" >/dev/null 2>&1; then
    echo "$want"
    return 0
  fi
  if command -v wg >/dev/null 2>&1; then
    local list
    list="$(wg show interfaces 2>/dev/null || true)"
    if [[ -n "$list" ]]; then
      # first interface
      echo "$list" | awk '{print $1; exit}'
      return 0
    fi
  fi
  # common names
  for cand in wg0 wg-syntropy wg1; do
    if command -v wg >/dev/null 2>&1 && wg show "$cand" >/dev/null 2>&1; then
      echo "$cand"
      return 0
    fi
  done
  return 1
}

IFACE=""
if IFACE="$(detect_wg_iface)"; then
  log "Host WireGuard OK: $IFACE"
  wg show "$IFACE" | head -n 8 || true
  export SYNTROPY_WG_INTERFACE="$IFACE"
  # Persist detected interface into .env for hub-agent compose
  if grep -q '^SYNTROPY_WG_INTERFACE=' "$ENV_FILE" 2>/dev/null; then
    sed -i.bak "s|^SYNTROPY_WG_INTERFACE=.*|SYNTROPY_WG_INTERFACE=${IFACE}|" "$ENV_FILE" && rm -f "${ENV_FILE}.bak"
  else
    echo "SYNTROPY_WG_INTERFACE=${IFACE}" >> "$ENV_FILE"
  fi
elif [[ "$INSTALL_WG" -eq 1 ]]; then
  log "Installing WireGuard via host-init.sh"
  bash deploy/wireguard/host-init.sh
  IFACE="${SYNTROPY_WG_INTERFACE:-wg-syntropy}"
  export SYNTROPY_WG_INTERFACE="$IFACE"
else
  log "WireGuard interface not found (looked for ${SYNTROPY_WG_INTERFACE:-wg-syntropy} and auto-detect)"
  if [[ "$STRICT_WG" -eq 1 ]]; then
    die "install WireGuard or re-run deploy with --install-wg / --no-strict-wg"
  fi
fi

# Hub public key: ALWAYS prefer live interface (env is often stale after host-init).
# Stale keys break every MikroTik handshake forever.
mkdir -p /etc/syntropy/wg
LIVE_PK=""
if [[ -n "${IFACE:-}" ]] && command -v wg >/dev/null 2>&1; then
  LIVE_PK="$(wg show "$IFACE" public-key 2>/dev/null | tr -d ' \n\r' || true)"
fi
if [[ -z "$LIVE_PK" && -f /etc/syntropy/wg/hub.pub ]]; then
  LIVE_PK="$(tr -d ' \n\r' < /etc/syntropy/wg/hub.pub)"
fi
if [[ -n "$LIVE_PK" ]]; then
  if [[ -n "${SYNTROPY_WG_HUB_PUBLIC_KEY:-}" && "$SYNTROPY_WG_HUB_PUBLIC_KEY" != "$LIVE_PK" ]]; then
    log "WARN: env hub pubkey STALE — overwriting with live interface key"
    log "  was: ${SYNTROPY_WG_HUB_PUBLIC_KEY}"
    log "  now: ${LIVE_PK}"
  else
    log "Hub public key: $LIVE_PK"
  fi
  export SYNTROPY_WG_HUB_PUBLIC_KEY="$LIVE_PK"
  printf '%s\n' "$LIVE_PK" > /etc/syntropy/wg/hub.pub
  chmod 644 /etc/syntropy/wg/hub.pub
  _pk="${LIVE_PK//&/\\&}"
  if grep -q '^SYNTROPY_WG_HUB_PUBLIC_KEY=' "$ENV_FILE" 2>/dev/null; then
    sed -i.bak "s|^SYNTROPY_WG_HUB_PUBLIC_KEY=.*|SYNTROPY_WG_HUB_PUBLIC_KEY=${_pk}|" "$ENV_FILE" && rm -f "${ENV_FILE}.bak"
  else
    echo "SYNTROPY_WG_HUB_PUBLIC_KEY=${LIVE_PK}" >> "$ENV_FILE"
  fi
elif [[ -z "${SYNTROPY_WG_HUB_PUBLIC_KEY:-}" ]]; then
  log "WARN: could not determine hub public key"
fi

# Re-load after possible .env updates
load_env_file "$ENV_FILE"

# ---------- Host firewall (required for SSL + RADIUS + WireGuard) ----------
open_tcp() {
  local p="$1"
  if command -v iptables >/dev/null 2>&1; then
    iptables -C INPUT -p tcp --dport "$p" -j ACCEPT 2>/dev/null \
      || iptables -I INPUT -p tcp --dport "$p" -j ACCEPT 2>/dev/null || true
  fi
  if command -v ufw >/dev/null 2>&1; then
    ufw allow "${p}/tcp" >/dev/null 2>&1 || true
  fi
}
open_udp() {
  local p="$1"
  if command -v iptables >/dev/null 2>&1; then
    iptables -C INPUT -p udp --dport "$p" -j ACCEPT 2>/dev/null \
      || iptables -I INPUT -p udp --dport "$p" -j ACCEPT 2>/dev/null || true
  fi
  if command -v ufw >/dev/null 2>&1; then
    ufw allow "${p}/udp" >/dev/null 2>&1 || true
  fi
}
log "Opening host ports: TCP 22/80/443, UDP 443/51820/1812/1813"
open_tcp 22
open_tcp 80
open_tcp 443
open_udp 443
open_udp 51820
open_udp 1812
open_udp 1813

# hub-agent binds 0.0.0.0:8090 so Docker can use host-gateway. Allow loopback +
# Docker bridge RFC1918, drop the public internet. Do not enable UFW here (SSH lockout).
if command -v iptables >/dev/null 2>&1; then
  iptables -C INPUT -p tcp --dport 8090 -i lo -j ACCEPT 2>/dev/null \
    || iptables -I INPUT -p tcp --dport 8090 -i lo -j ACCEPT 2>/dev/null || true
  iptables -C INPUT -p tcp --dport 8090 -s 172.16.0.0/12 -j ACCEPT 2>/dev/null \
    || iptables -I INPUT -p tcp --dport 8090 -s 172.16.0.0/12 -j ACCEPT 2>/dev/null || true
  iptables -C INPUT -p tcp --dport 8090 -s 192.168.0.0/16 -j ACCEPT 2>/dev/null \
    || iptables -I INPUT -p tcp --dport 8090 -s 192.168.0.0/16 -j ACCEPT 2>/dev/null || true
  iptables -C INPUT -p tcp --dport 8090 -j DROP 2>/dev/null \
    || iptables -A INPUT -p tcp --dport 8090 -j DROP 2>/dev/null || true
  log "hub-agent :8090 denied from public INPUT (loopback + Docker still allowed)"
  if command -v netfilter-persistent >/dev/null 2>&1; then
    netfilter-persistent save >/dev/null 2>&1 || true
  elif command -v iptables-save >/dev/null 2>&1; then
    mkdir -p /etc/iptables
    iptables-save > /etc/iptables/rules.v4 2>/dev/null || true
  fi
fi
if command -v ufw >/dev/null 2>&1; then
  ufw deny 8090/tcp >/dev/null 2>&1 || true
  if ufw status 2>/dev/null | grep -qi 'Status: inactive'; then
    log "UFW inactive (OK). If HTTPS fails externally, open TCP 80/443 in Contabo Cloud Firewall."
  fi
fi

# Daily gzip dump. Copy /var/backups/syntropy off-box.
install -d -m 700 /var/backups/syntropy
cat > /etc/cron.d/syntropy-backup <<EOF
SHELL=/bin/sh
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
0 3 * * * root cd $ROOT && BACKUP_DIR=/var/backups/syntropy /bin/sh $ROOT/deploy/compose/backup.sh >> /var/log/syntropy-backup.log 2>&1
EOF
chmod 644 /etc/cron.d/syntropy-backup
log "Installed daily backup cron (03:00 Africa/Lagos) → /var/backups/syntropy"

# ---------- Caddy site extras (www redirect + raw-IP HTTP fallback) ----------
caddy_is_domain_site() {
  local s="${CADDY_SITE:-}"
  [[ -n "$s" && "$s" == *.* && "$s" != :* ]]
}

OPTIONAL_DIR="$ROOT/deploy/compose/caddy-optional"
mkdir -p "$OPTIONAL_DIR"
rm -f "$OPTIONAL_DIR/www.caddy" "$OPTIONAL_DIR/ip-http.caddy" "$OPTIONAL_DIR/admin.caddy"

if caddy_is_domain_site; then
  CANON="${CADDY_CANONICAL_HOST:-$CADDY_SITE}"
  CANON="${CANON%%,*}"
  CANON="${CANON// /}"
  WWW="${CADDY_WWW_SITE:-}"
  if [[ -n "$WWW" ]]; then
    log "Caddy www redirect: ${WWW} → https://${CANON}"
    cat > "$OPTIONAL_DIR/www.caddy" <<EOF
${WWW} {
	header -Server
	redir https://${CANON}{uri} permanent
}
EOF
  fi
  IPFB="${CADDY_IP_FALLBACK:-}"
  if [[ -z "$IPFB" && -n "${SYNTROPY_WG_HUB_ENDPOINT:-}" ]]; then
    IPFB="${SYNTROPY_WG_HUB_ENDPOINT%%:*}"
  fi
  if [[ "$IPFB" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    log "Caddy IP HTTP fallback: http://${IPFB} (existing captive portals)"
    cat > "$OPTIONAL_DIR/ip-http.caddy" <<EOF
http://${IPFB} {
	import syntropy_proxy
}
EOF
  fi
  ADMIN_SITE="${CADDY_ADMIN_SITE:-}"
  if [[ -n "$ADMIN_SITE" ]]; then
    case ",${SYNTROPY_CORS_ORIGINS:-}," in
      *",https://admin.syntropy.com.ng,"*) ;;
      *) echo "WARN: CADDY_ADMIN_SITE is set but SYNTROPY_CORS_ORIGINS lacks https://admin.syntropy.com.ng; the console cannot call the API" >&2 ;;
    esac
    log "Caddy admin console: https://${ADMIN_SITE} -> admin:8080"
    cat > "$OPTIONAL_DIR/admin.caddy" <<EOF
${ADMIN_SITE} {
	header {
		-Server
	}
	reverse_proxy admin:8080
}
EOF
  fi
  log "Domain mode: Caddy Automatic HTTPS for ${CADDY_SITE} (skip self-signed IP certs)"
else
  log "Local/IP mode: CADDY_SITE=${CADDY_SITE:-:80} (auto_https off expected)"
fi

# ---------- Compose stack ----------
COMPOSE=(docker compose --env-file "$ENV_FILE" -f deploy/compose/docker-compose.yml)
log "Building & starting full stack (caddy + core + edge)"
"${COMPOSE[@]}" up -d --build --remove-orphans

dump_fail() {
  echo "---- compose ps ----" >&2
  "${COMPOSE[@]}" ps >&2 || true
  echo "---- recent logs (api/web/caddy/hub/radius) ----" >&2
  "${COMPOSE[@]}" logs --tail=80 api web caddy hub-agent radius 2>&1 | tail -n 200 >&2 || true
}

log "Waiting for API (internal healthz)"
API_OK=0
for i in $(seq 1 90); do
  if "${COMPOSE[@]}" exec -T api wget -qO- http://127.0.0.1:8080/healthz 2>/dev/null | grep -q ok; then
    log "API healthy"
    API_OK=1
    break
  fi
  sleep 2
done
if [[ "$API_OK" -ne 1 ]]; then
  dump_fail
  die "API health timeout"
fi

log "Waiting for Caddy admin API"
CADDY_OK=0
for i in $(seq 1 45); do
  if docker exec syntropy-caddy wget -qO- http://127.0.0.1:2019/config/ >/dev/null 2>&1; then
    log "Caddy admin API healthy"
    CADDY_OK=1
    break
  fi
  sleep 2
done
if [[ "$CADDY_OK" -ne 1 ]]; then
  dump_fail
  die "Caddy admin API health timeout"
fi

log "Waiting for worker health"
WORKER_OK=0
for i in $(seq 1 45); do
  if "${COMPOSE[@]}" exec -T worker wget -qO- http://127.0.0.1:8081/healthz 2>/dev/null | grep -q ok; then
    log "worker healthy"
    WORKER_OK=1
    break
  fi
  sleep 2
done
if [[ "$WORKER_OK" -ne 1 ]]; then
  log "WARN: worker health not ready (API already up; worker may still be starting)"
  "${COMPOSE[@]}" logs --tail=40 worker 2>&1 || true
fi

log "Checking hub-agent (127.0.0.1:8090)"
if curl -sf --max-time 3 "http://127.0.0.1:8090/healthz" 2>/dev/null | grep -q ok; then
  log "hub-agent healthy"
else
  log "WARN: hub-agent not healthy yet (peer apply may fail until fixed)"
  "${COMPOSE[@]}" logs --tail=40 hub-agent 2>&1 || true
fi

log "WireGuard hub status"
if command -v wg >/dev/null 2>&1; then
  IFACE_NOW="${SYNTROPY_WG_INTERFACE:-}"
  if [[ -z "$IFACE_NOW" ]]; then
    IFACE_NOW="$(wg show interfaces 2>/dev/null | awk '{print $1; exit}')"
  fi
  if [[ -n "$IFACE_NOW" ]]; then
    wg show "$IFACE_NOW" | head -n 20 || true
    log "Hub public key: $(wg show "$IFACE_NOW" public-key 2>/dev/null || true)"
  else
    log "WARN: no WireGuard interface up — routers cannot handshake"
  fi
fi

if caddy_is_domain_site; then
  CANON="${CADDY_CANONICAL_HOST:-$CADDY_SITE}"
  CANON="${CANON%%,*}"
  CANON="${CANON// /}"
  log "Waiting for trusted HTTPS https://${CANON}/healthz (ACME)"
  TLS_OK=0
  for i in $(seq 1 45); do
    if curl -sf --max-time 8 "https://${CANON}/healthz" 2>/dev/null | grep -qi ok; then
      TLS_OK=1
      break
    fi
    sleep 2
  done
  if [[ "$TLS_OK" -eq 1 ]]; then
    log "HTTPS OK — publicly trusted certificate"
    echo | openssl s_client -connect "${CANON}:443" -servername "$CANON" 2>/dev/null \
      | openssl x509 -noout -issuer -subject -dates 2>/dev/null | head -8 || true
  else
    log "WARN: trusted HTTPS not ready for ${CANON}"
    log "  1) DNS A ${CANON} must point at this VPS"
    log "  2) Contabo Cloud Firewall: allow TCP 80 (ACME) and 443"
    log "  3) docker logs syntropy-caddy"
    "${COMPOSE[@]}" logs --tail=80 caddy 2>&1 || true
  fi
  IPFB="${CADDY_IP_FALLBACK:-}"
  if [[ "$IPFB" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    if curl -sf --max-time 5 "http://${IPFB}/healthz" 2>/dev/null | grep -qi ok; then
      log "IP HTTP fallback OK (http://${IPFB}/healthz)"
    else
      log "WARN: IP HTTP fallback not responding on http://${IPFB}/healthz"
    fi
  fi
else
  log "Local HTTP check"
  if curl -sf --max-time 5 "http://127.0.0.1/healthz" 2>/dev/null | grep -qi ok; then
    log "HTTP OK on :80"
  else
    log "WARN: HTTP :80 /healthz not responding"
    "${COMPOSE[@]}" logs --tail=40 caddy 2>&1 || true
  fi
fi

log "Waiting for FreeRADIUS (UDP 1812)"
RADIUS_OK=0
for i in $(seq 1 30); do
  if docker logs syntropy-radius 2>&1 | grep -q "Ready to process requests"; then
    RADIUS_OK=1
    break
  fi
  if docker logs syntropy-radius 2>&1 | grep -q "Errors reading or parsing"; then
    dump_fail
    die "FreeRADIUS config failed to parse — NAS logins will time out"
  fi
  if ! docker ps --format '{{.Names}}' | grep -qx syntropy-radius; then
    dump_fail
    die "syntropy-radius container is not running"
  fi
  sleep 2
done
if [[ "$RADIUS_OK" -eq 1 ]]; then
  log "FreeRADIUS ready"
else
  dump_fail
  die "FreeRADIUS did not become ready (UDP 1812). Check docker logs syntropy-radius"
fi

log "Deploy complete"
PUBLIC="${SYNTROPY_PUBLIC_HOST:-$(hostname -I 2>/dev/null | awk '{print $1}')}"
if caddy_is_domain_site; then
  echo "  App (Caddy):  https://${PUBLIC}/"
  echo "  Health:       https://${PUBLIC}/healthz"
else
  echo "  App (Caddy):  http://${PUBLIC}/"
  echo "  Health:       http://${PUBLIC}/healthz"
fi
echo "  Hub-agent:    http://127.0.0.1:8090/healthz (loopback; not public)"
echo "  WG iface:     ${SYNTROPY_WG_INTERFACE:-unknown}"
echo "  Next:         open the platform-admin setup link printed by the api:"
echo "                  ${COMPOSE[*]} logs api | grep setup_url"
echo "                  -> choose your admin password, sign in at /admin,"
echo "                     then mint tenant codes under Platform > Activation codes."
echo "                (self-serve signup is closed on a public host — ADR 0013;"
echo "                 customers onboard at /get-started with an activation code;"
echo "                 provision-admin stays available for disaster recovery)"
