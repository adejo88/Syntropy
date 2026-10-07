#!/usr/bin/env bash
# Deploy Syntropy to a single VPS from your laptop (fresh or existing).
#
# Fresh wipe (Ubuntu): one command installs OS packages, Docker, WireGuard,
# firewall persist, generates production secrets, builds the stack.
#
#   ssh-copy-id root@HOST
#   ./deploy/vps/deploy.sh root@HOST
#
# Usage:
#   ./deploy/vps/deploy.sh root@169.58.144.247
#   ENV_FILE=./deploy/compose/.env ./deploy/vps/deploy.sh root@HOST
#   ./deploy/vps/deploy.sh root@HOST --no-install-wg
#   ./deploy/vps/deploy.sh root@HOST --no-strict-wg
#
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
REMOTE_DIR="${REMOTE_DIR:-/opt/syntropy}"
ENV_FILE="${ENV_FILE:-$ROOT/deploy/compose/.env}"
EXTRA_REMOTE_ARGS=()

TARGET="${1:-${VPS:-}}"
if [[ -z "$TARGET" || "$TARGET" == -* ]]; then
  echo "Usage: $0 user@host [--no-install-wg] [--no-strict-wg]" >&2
  echo "  ENV_FILE=path/to/.env REMOTE_DIR=/opt/syntropy $0 user@host" >&2
  exit 1
fi
shift || true
for arg in "$@"; do
  EXTRA_REMOTE_ARGS+=("$arg")
done

log() { echo "==> $*"; }
die() { echo "error: $*" >&2; exit 1; }

log "Provisioning $ENV_FILE (create + fill placeholder secrets)"
bash "$ROOT/deploy/vps/provision-env.sh" "$ENV_FILE"

# --- SSH multiplexing: one auth for ssh / rsync / scp ---
# Prefer: ssh-copy-id (no password). Else:
#   - Interactive TTY: enter password once (ControlMaster reuses session)
#   - Non-interactive: SSHPASS=... (requires sshpass) or SSH_IDENTITY=~/.ssh/id_ed25519
#
# ControlPath must stay SHORT: Unix domain sockets cap ~104 bytes. macOS $TMPDIR
# under /var/folders/... is too long — always use /tmp with a tiny name.
CTRL_DIR="/tmp/sy$$"
mkdir -p "$CTRL_DIR"
chmod 700 "$CTRL_DIR"
# %C = short connection hash (OpenSSH ≥6.7). Full path e.g. /tmp/sy1234/ab12… ≪ 104.
CTRL_PATH="$CTRL_DIR/%C"
SSH_BASE_OPTS=(
  -o ControlMaster=auto
  -o "ControlPath=$CTRL_PATH"
  -o ControlPersist=15m
  -o StrictHostKeyChecking=accept-new
  -o ServerAliveInterval=30
  -o ServerAliveCountMax=6
  -o ConnectTimeout=20
)
if [[ -n "${SSH_IDENTITY:-}" ]]; then
  SSH_BASE_OPTS+=(-i "$SSH_IDENTITY" -o IdentitiesOnly=yes)
fi

# Optional password auth without re-prompting (sshpass). Never log the password.
USE_SSHPASS=0
if [[ -n "${SSHPASS:-}" ]]; then
  if command -v sshpass >/dev/null 2>&1; then
    USE_SSHPASS=1
    log "Using SSHPASS (sshpass) for authentication"
  else
    die "SSHPASS is set but sshpass is not installed (brew install hudochenkov/sshpass/sshpass)"
  fi
fi

cleanup() {
  if [[ "$USE_SSHPASS" -eq 1 ]]; then
    sshpass -e ssh -O exit "${SSH_BASE_OPTS[@]}" "$TARGET" 2>/dev/null || true
  else
    ssh -O exit "${SSH_BASE_OPTS[@]}" "$TARGET" 2>/dev/null || true
  fi
  rm -rf "$CTRL_DIR" 2>/dev/null || true
  unset SSHPASS 2>/dev/null || true
}
trap cleanup EXIT

if [[ "$USE_SSHPASS" -eq 1 ]]; then
  ssh_c()  { sshpass -e ssh "${SSH_BASE_OPTS[@]}" "$@"; }
  scp_c()  { sshpass -e scp "${SSH_BASE_OPTS[@]}" "$@"; }
  RSYNC_RSH="sshpass -e ssh ${SSH_BASE_OPTS[*]}"
else
  ssh_c()  { ssh  "${SSH_BASE_OPTS[@]}" "$@"; }
  scp_c()  { scp  "${SSH_BASE_OPTS[@]}" "$@"; }
  RSYNC_RSH="ssh ${SSH_BASE_OPTS[*]}"
fi

log "Target $TARGET  remote=$REMOTE_DIR"
if [[ "$USE_SSHPASS" -eq 1 ]]; then
  log "Establishing SSH session via sshpass…"
else
  log "Establishing SSH session (enter password once if no key)…"
fi
# Opens ControlMaster; subsequent commands reuse it
ssh_c "$TARGET" "mkdir -p '$REMOTE_DIR' && echo ok" >/dev/null

log "Installing bootstrap tools on the VPS (rsync, curl, ca-certificates)"
ssh_c "$TARGET" "export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq
    apt-get install -y -qq rsync curl ca-certificates
  fi
  mkdir -p '$REMOTE_DIR'"

log "Syncing repository (rsync)"
rsync -az --delete \
  -e "$RSYNC_RSH" \
  --exclude '.git' \
  --exclude 'node_modules' \
  --exclude '**/node_modules' \
  --exclude 'apps/web/.next' \
  --exclude '**/.next' \
  --exclude 'services/api/bin' \
  --exclude 'services/hub-agent/bin' \
  --exclude '.env' \
  --exclude 'deploy/compose/.env' \
  --exclude '.DS_Store' \
  "$ROOT/" "$TARGET:$REMOTE_DIR/"

log "Uploading env → $REMOTE_DIR/deploy/compose/.env"
scp_c -q "$ENV_FILE" "$TARGET:$REMOTE_DIR/deploy/compose/.env"
ssh_c "$TARGET" "chmod 600 '$REMOTE_DIR/deploy/compose/.env'"

log "Remote bootstrap (packages + Docker + WireGuard + firewall + compose)"
# shellcheck disable=SC2029
REMOTE_ARGS="${EXTRA_REMOTE_ARGS[*]:-}"
ssh_c "$TARGET" "cd '$REMOTE_DIR' && bash deploy/vps/remote-bootstrap.sh $REMOTE_ARGS"

log "Pulling updated .env (live WireGuard public key)"
scp_c -q "$TARGET:$REMOTE_DIR/deploy/compose/.env" "$ENV_FILE"
chmod 600 "$ENV_FILE"

log "Done."
PUBLIC_HOST="$(grep -E '^SYNTROPY_PUBLIC_HOST=' "$ENV_FILE" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)"
PUBLIC_HOST="${PUBLIC_HOST:-$TARGET}"
PUBLIC_HOST="${PUBLIC_HOST#*@}"
CADDY_SITE="$(grep -E '^CADDY_SITE=' "$ENV_FILE" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)"
SCHEME=http
if [[ "$CADDY_SITE" == *.* && "$CADDY_SITE" != :* ]]; then
  SCHEME=https
fi
echo "  App:     ${SCHEME}://${PUBLIC_HOST}/"
echo "  Health:  ${SCHEME}://${PUBLIC_HOST}/healthz"
echo "  Next:    Claim the platform admin (signup is closed on a public host — ADR 0013):"
echo "           ssh $TARGET \"cd $REMOTE_DIR && docker compose --env-file deploy/compose/.env -f deploy/compose/docker-compose.yml logs api | grep setup_url\""
echo "           open the setup URL, set your password, sign in at /admin, mint tenant codes."
echo "  Re-run:  $0 $TARGET"
