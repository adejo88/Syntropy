#!/usr/bin/env bash
# PR-30: compose smoke — health endpoints for all core services
set -euo pipefail
API="${SYNTROPY_PUBLIC_API_BASE:-http://localhost:8080}"
HUB="${SYNTROPY_HUB_AGENT_BASE_URL:-http://localhost:8090}"
WEB="${SYNTROPY_PUBLIC_PORTAL_BASE:-http://localhost:3000}"

echo "smoke: api healthz"
curl -sf "$API/healthz" | grep -q ok
echo "smoke: api readyz"
curl -sf "$API/readyz" | grep -q ready
echo "smoke: hub-agent"
curl -sf "$HUB/healthz" | grep -q ok
echo "smoke: web"
code=$(curl -s -o /dev/null -w "%{http_code}" "$WEB/")
test "$code" = "200"
echo "compose smoke PASSED"
