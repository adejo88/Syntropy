#!/usr/bin/env bash
# Phase 0.5 + 1 demo: fleet bootstrap, packages, portal intent, mock webhook, provision
set -euo pipefail

API="${SYNTROPY_PUBLIC_API_BASE:-http://localhost:18080}"
HUB="${SYNTROPY_HUB_AGENT_BASE_URL:-http://localhost:8090}"
EMAIL="owner+p1@lab.syntropy.io"
PASS="correct-horse-battery"
SLUG="lab-gate-p1"

echo "==> hub-agent health"
curl -sf "$HUB/healthz" | grep -q ok
echo ok

echo "==> core health"
curl -sf "$API/healthz" | grep -q ok
curl -sf "$API/readyz" | grep -q ready
echo ok

echo "==> create org (or login if exists)"
CREATE=$(curl -s -X POST "$API/v1/orgs" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"Phase1 Lab\",\"owner_email\":\"$EMAIL\",\"owner_password\":\"$PASS\"}" || true)
if echo "$CREATE" | grep -q '"id"'; then
  echo "org created"
else
  echo "org may exist; continuing"
fi

LOGIN=$(curl -sf -X POST "$API/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}")
TOKEN=$(echo "$LOGIN" | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
AUTH="Authorization: Bearer $TOKEN"

echo "==> paystack credentials"
curl -sf -X PUT "$API/v1/orgs/me/paystack" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"public_key":"pk_test_phase1","secret":"sk_test_phase1_hmac_secret"}' >/dev/null

PATH_TOKEN=$(curl -sf "$API/v1/orgs/me/paystack" -H "$AUTH" | python3 -c 'import sys,json; u=json.load(sys.stdin)["webhook_url"]; print(u.rstrip("/").split("/")[-1])')
echo "webhook path token=$PATH_TOKEN"

echo "==> site + router"
SITE=$(curl -sf -X POST "$API/v1/sites" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"Main Gate P1","timezone":"Africa/Lagos"}')
SITE_ID=$(echo "$SITE" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')

ROUTER=$(curl -sf -X POST "$API/v1/routers" -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"site_id\":\"$SITE_ID\",\"name\":\"Gate AP\",\"portal_slug\":\"$SLUG\",\"enforcement_mode\":\"radius\",\"hotspot_login_base_url\":\"http://10.10.0.1/login\"}")
ROUTER_ID=$(echo "$ROUTER" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')
echo "router=$ROUTER_ID"

echo "==> bootstrap RSC"
BOOT=$(curl -sf -X POST "$API/v1/routers/$ROUTER_ID/bootstrap" -H "$AUTH")
echo "$BOOT" | python3 -c 'import sys,json; b=json.load(sys.stdin); assert "persistent-keepalive=25s" in b["rsc"]; assert b["wireguard"]["private_key_once"]; print("rsc+secrets ok")'

echo "==> package"
PKG=$(curl -sf -X POST "$API/v1/packages" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"1 Hour 2M","service_type":"hotspot","price_kobo":50000,"duration_sec":3600,"rate_limit":"2M/5M","shared_users":1,"active":true}')
PKG_ID=$(echo "$PKG" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')

echo "==> portal packages"
curl -sf "$API/v1/portal/$SLUG/packages" | python3 -c 'import sys,json; d=json.load(sys.stdin); assert len(d["items"])>=1; print("portal packages", len(d["items"]))'

echo "==> create intent"
INTENT=$(curl -sf -X POST "$API/v1/portal/intents" -H 'Content-Type: application/json' \
  -d "{\"package_id\":\"$PKG_ID\",\"router_slug\":\"$SLUG\",\"phone\":\"2348012345678\"}")
INTENT_ID=$(echo "$INTENT" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')
REF=$(echo "$INTENT" | python3 -c 'import sys,json; print(json.load(sys.stdin)["paystack_reference"])')
echo "intent=$INTENT_ID ref=$REF"

echo "==> simulate charge.success webhook"
BODY=$(python3 - <<PY
import json
print(json.dumps({
  "event": "charge.success",
  "data": {
    "id": 991122,
    "reference": "$REF",
    "amount": 50000,
    "channel": "card",
    "status": "success"
  }
}))
PY
)
SIG=$(python3 - <<PY
import hmac, hashlib
secret=b"sk_test_phase1_hmac_secret"
body='''$BODY'''.encode()
print(hmac.new(secret, body, hashlib.sha512).hexdigest())
PY
)
curl -sf -X POST "$API/v1/webhooks/paystack/$PATH_TOKEN" \
  -H "Content-Type: application/json" \
  -H "x-paystack-signature: $SIG" \
  -d "$BODY" | grep -q ok
echo "webhook ok"

echo "==> wait for worker provision"
for i in $(seq 1 30); do
  ST=$(curl -sf "$API/v1/portal/intents/$INTENT_ID" | python3 -c 'import sys,json; print(json.load(sys.stdin)["status"])')
  echo "  status=$ST"
  if [ "$ST" = "fulfilled" ]; then
    break
  fi
  sleep 1
done
test "$ST" = "fulfilled"

ENT=$(curl -sf "$API/v1/portal/intents/$INTENT_ID" | python3 -c 'import sys,json; print(json.load(sys.stdin).get("entitlement_id",""))')
test -n "$ENT"
LOGIN=$(curl -sf "$API/v1/portal/entitlements/$ENT/hotspot_login")
echo "$LOGIN" | python3 -c 'import sys,json; d=json.load(sys.stdin); assert d["hotspot_login"]["username"].startswith("e_"); assert d["hotspot_login"]["password"]; print("hotspot login", d["hotspot_login"]["username"])'

echo "==> double webhook idempotent"
curl -sf -X POST "$API/v1/webhooks/paystack/$PATH_TOKEN" \
  -H "Content-Type: application/json" \
  -H "x-paystack-signature: $SIG" \
  -d "$BODY" >/dev/null

echo ""
echo "Phase 0.5/1 demo PASSED — bootstrap, intent, HMAC webhook, RADIUS provision"
