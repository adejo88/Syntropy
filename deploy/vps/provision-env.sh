#!/usr/bin/env bash
# Fill production secrets in a Syntropy .env. Idempotent: never overwrites
# a value that does not look like a placeholder. Missing keys are created.
# When you add a required compose variable, add a fill()/ensure_user() here.
#
#   ./deploy/vps/provision-env.sh [path/to/.env]
#
# If the file is missing, copies deploy/vps/env.example first.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
ENV_FILE="${1:-$ROOT/deploy/compose/.env}"
EXAMPLE="${ENV_EXAMPLE:-$ROOT/deploy/vps/env.example}"

log() { echo "==> $*"; }

is_placeholder() {
  local v="${1:-}"
  v="$(printf '%s' "$v" | tr '[:upper:]' '[:lower:]' | tr -d '[:space:]')"
  if [[ -z "$v" ]]; then
    return 0
  fi
  case "$v" in
    *change-me*|*change_me*|*changeme*|*lab-hub-token*) return 0 ;;
    aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa=) return 0 ;;
    5dhejdu6swkzgr/0kfruxzbtkgfdrpaszky9dz0pdfq=) return 0 ;;
  esac
  return 1
}

env_get() {
  local key="$1" line val
  line="$(grep -E "^${key}=" "$ENV_FILE" 2>/dev/null | tail -n 1 || true)"
  [[ -z "$line" ]] && return 0
  val="${line#*=}"
  val="${val%$'\r'}"
  if [[ "$val" =~ ^\"(.*)\"$ ]]; then
    val="${BASH_REMATCH[1]}"
  elif [[ "$val" =~ ^\'(.*)\'$ ]]; then
    val="${BASH_REMATCH[1]}"
  fi
  printf '%s' "$val"
}

upsert_env() {
  local key="$1" val="$2"
  python3 - "$ENV_FILE" "$key" "$val" <<'PY'
import sys
path, key, val = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    lines = open(path, encoding="utf-8").read().splitlines()
except FileNotFoundError:
    lines = []
out, found = [], False
for line in lines:
    raw = line.lstrip()
    if raw.startswith("#") or "=" not in line:
        out.append(line)
        continue
    k = line.split("=", 1)[0].strip()
    if k == key:
        out.append(f"{key}={val}")
        found = True
    else:
        out.append(line)
if not found:
    out.append(f"{key}={val}")
with open(path, "w", encoding="utf-8") as f:
    f.write("\n".join(out) + "\n")
PY
}

need() { command -v "$1" >/dev/null 2>&1 || { echo "error: $1 required" >&2; exit 1; }; }
need openssl
need python3

if [[ ! -f "$ENV_FILE" ]]; then
  [[ -f "$EXAMPLE" ]] || { echo "error: missing $EXAMPLE" >&2; exit 1; }
  mkdir -p "$(dirname "$ENV_FILE")"
  cp "$EXAMPLE" "$ENV_FILE"
  chmod 600 "$ENV_FILE"
  log "Created $ENV_FILE from $(basename "$EXAMPLE")"
fi

fill() {
  local key="$1" gen="$2" cur
  cur="$(env_get "$key")"
  if is_placeholder "$cur"; then
    upsert_env "$key" "$gen"
    log "Generated $key"
    return 0
  fi
  return 1
}

# Non-secret identity: set a stable default when the key is missing, never rotate.
ensure_user() {
  local key="$1" def="$2" cur
  cur="$(env_get "$key")"
  if [[ -z "$cur" ]]; then
    upsert_env "$key" "$def"
    log "Set $key=$def"
  fi
}

CHANGED=0
fill POSTGRES_SUPERUSER_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
fill POSTGRES_APP_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
fill POSTGRES_MIGRATE_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
fill POSTGRES_RADIUS_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
ensure_user POSTGRES_RADIUS_USER "syntropy_radius"
# Multitenant stack: the worker logs in as its own role (RLS, CoA definer).
fill POSTGRES_WORKER_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
ensure_user POSTGRES_WORKER_USER "syntropy_worker"
fill POSTGRES_AUTHULA_PASSWORD "$(openssl rand -hex 24)" && CHANGED=1
ensure_user SYNTROPY_IMAGE_TAG "production"
ensure_user SYNTROPY_AUTHULA_ISSUER "syntropy-authula"
ensure_user SYNTROPY_AUTHULA_AUDIENCE "syntropy-authula-api"
fill SYNTROPY_JWT_ACCESS_SECRET "$(openssl rand -base64 48 | tr -d '\n')" && CHANGED=1
fill SYNTROPY_JWT_REFRESH_SECRET "$(openssl rand -base64 48 | tr -d '\n')" && CHANGED=1
fill SYNTROPY_HUB_AGENT_TOKEN "$(openssl rand -hex 32)" && CHANGED=1
fill SYNTROPY_RADIUS_SECRET "$(openssl rand -hex 16)" && CHANGED=1
fill SYNTROPY_KMS_MASTER_KEY_B64 "$(openssl rand -base64 32 | tr -d '\n')" && CHANGED=1
fill SYNTROPY_AUTHULA_SECRET "$(openssl rand -base64 32 | tr -d '\n')" && CHANGED=1
fill PGADMIN_DEFAULT_PASSWORD "$(openssl rand -hex 16)" && CHANGED=1 || true

require_set() {
  local key="$1" cur
  cur="$(env_get "$key")"
  if is_placeholder "$cur"; then
    echo "error: $key is missing or still a placeholder in $ENV_FILE" >&2
    exit 1
  fi
}
require_set POSTGRES_SUPERUSER_PASSWORD
require_set POSTGRES_APP_PASSWORD
require_set POSTGRES_MIGRATE_PASSWORD
require_set POSTGRES_RADIUS_PASSWORD
require_set POSTGRES_RADIUS_USER
require_set POSTGRES_WORKER_PASSWORD
require_set POSTGRES_WORKER_USER
require_set POSTGRES_AUTHULA_PASSWORD
require_set SYNTROPY_AUTHULA_SECRET
require_set SYNTROPY_AUTHULA_ISSUER
require_set SYNTROPY_AUTHULA_AUDIENCE

if [[ "$CHANGED" -eq 1 ]]; then
  log "Secrets written to $ENV_FILE (mode 600). Keep a copy off the VPS."
else
  log "Existing secrets in $ENV_FILE look real — left unchanged"
fi
chmod 600 "$ENV_FILE"
