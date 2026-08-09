#!/usr/bin/env bash
# Compose smoke — health through Caddy (public front) + hub-agent loopback
set -euo pipefail

# Public front door (Caddy). Override for production domain.
APP="${SYNTROPY_PUBLIC_APP_BASE:-http://localhost}"
# Strip trailing slash
APP="${APP%/}"
HUB="${SYNTROPY_HUB_SMOKE_URL:-http://127.0.0.1:8090}"

echo "smoke: caddy → api /healthz"
curl -sfk "$APP/healthz" | grep -q ok
echo "smoke: caddy → api /readyz"
curl -sfk "$APP/readyz" | grep -q ready
echo "smoke: hub-agent (host loopback)"
curl -sf "$HUB/healthz" | grep -q ok
echo "smoke: caddy → web"
code=$(curl -sfk -o /dev/null -w "%{http_code}" "$APP/")
test "$code" = "200"
echo "compose smoke PASSED"
