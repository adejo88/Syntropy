#!/usr/bin/env bash
# Compose smoke — health through Caddy (public front) + hub-agent loopback
set -euo pipefail

# Public front door (Caddy). Override for production domain.
APP="${SYNTROPY_PUBLIC_APP_BASE:-http://localhost}"
# Strip trailing slash
APP="${APP%/}"
HUB="${SYNTROPY_HUB_SMOKE_URL:-http://127.0.0.1:8090}"

# Require a publicly trusted cert on production HTTPS. Keep -k for localhost / HTTP.
CURL=(curl -sf --max-time 15)
if [[ "$APP" =~ ^https://(localhost|127\.0\.0\.1)(:[0-9]+)?$ ]]; then
  CURL=(curl -sfk --max-time 15)
elif [[ "$APP" != https://* ]]; then
  CURL=(curl -sfk --max-time 15)
fi

echo "smoke: caddy → api /healthz"
"${CURL[@]}" "$APP/healthz" | grep -q ok
echo "smoke: caddy → api /readyz"
"${CURL[@]}" "$APP/readyz" | grep -q ready
echo "smoke: hub-agent (host loopback)"
curl -sf --max-time 8 "$HUB/healthz" | grep -q ok
echo "smoke: caddy → web"
code=$("${CURL[@]}" -o /dev/null -w "%{http_code}" "$APP/")
test "$code" = "200"
echo "compose smoke PASSED"
