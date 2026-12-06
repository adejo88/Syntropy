#!/usr/bin/env bash
# Switch /opt/syntropy/.env hostname mode without rotating secrets or touching Postgres.
#
#   cutover-env.sh mode-a   # app.syntropy.com.ng + platform.syntropy.com.ng
#   cutover-env.sh mode-b   # syntropy.com.ng apex + www + admin.syntropy.com.ng
#
# Run as deploy (or root). Then: syntropy-compose up -d
set -euo pipefail
umask 077

ROOT="${SYNTROPY_ROOT:-/opt/syntropy}"
ENV_FILE="$ROOT/.env"
mode="${1:?usage: cutover-env.sh mode-a|mode-b}"

[ -f "$ENV_FILE" ] || { echo "missing $ENV_FILE" >&2; exit 1; }

has() { grep -q "^$1=" "$ENV_FILE"; }
set_kv() {
  if has "$1"; then
    local esc
    esc=$(printf '%s' "$2" | sed -e 's/[&\\]/\\&/g')
    sed -i "s|^$1=.*|$1=$esc|" "$ENV_FILE"
  else
    printf '%s=%s\n' "$1" "$2" >>"$ENV_FILE"
  fi
}

case "$mode" in
  mode-a)
    # Pre-cutover on .ng subdomains. Do not steal live admin.syntropy.com.ng (OpenShip).
    set_kv SYNTROPY_BASE_DOMAIN syntropy.com.ng
    set_kv SYNTROPY_TENANT_HOSTS app.syntropy.com.ng
    set_kv SYNTROPY_ADMIN_HOSTS platform.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_APP_BASE https://app.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_API_BASE https://app.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_PORTAL_BASE https://app.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_HOST app.syntropy.com.ng
    set_kv SYNTROPY_CORS_ORIGINS https://app.syntropy.com.ng,https://platform.syntropy.com.ng
    set_kv SYNTROPY_ADMIN_ORIGINS https://platform.syntropy.com.ng
    set_kv SYNTROPY_WG_ENDPOINT_HOST app.syntropy.com.ng
    ;;
  mode-b)
    set_kv SYNTROPY_BASE_DOMAIN syntropy.com.ng
    set_kv SYNTROPY_TENANT_HOSTS syntropy.com.ng,www.syntropy.com.ng
    set_kv SYNTROPY_ADMIN_HOSTS admin.syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_APP_BASE https://syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_API_BASE https://syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_PORTAL_BASE https://syntropy.com.ng
    set_kv SYNTROPY_PUBLIC_HOST syntropy.com.ng
    set_kv SYNTROPY_CORS_ORIGINS https://syntropy.com.ng,https://www.syntropy.com.ng,https://admin.syntropy.com.ng
    set_kv SYNTROPY_ADMIN_ORIGINS https://admin.syntropy.com.ng
    set_kv SYNTROPY_WG_ENDPOINT_HOST syntropy.com.ng
    ;;
  *)
    echo "usage: cutover-env.sh mode-a|mode-b" >&2
    exit 1
    ;;
esac

echo "hostname mode $mode written to $ENV_FILE"
echo "next: /opt/syntropy/bin/syntropy-compose up -d"
