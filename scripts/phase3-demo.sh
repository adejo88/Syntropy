#!/usr/bin/env bash
# Phase 3 demo: agent wallet, vouchers, redeem, expenses, P&L
set -euo pipefail
API="${SYNTROPY_PUBLIC_API_BASE:-http://localhost:8080}"
EMAIL="owner+p3@lab.syntropy.io"
PASS="correct-horse-battery"
PHONE="234809999$(printf '%04d' $((RANDOM%10000)))"
PIN="4321"
SUF="${RANDOM}"
SLUG="lab-gate-p3-${SUF}"

echo "==> health"
curl -sf "$API/healthz" >/dev/null

echo "==> org"
curl -s -X POST "$API/v1/orgs" -H 'Content-Type: application/json' \
  -d "{\"name\":\"Phase3 Lab\",\"owner_email\":\"$EMAIL\",\"owner_password\":\"$PASS\"}" >/dev/null || true
LOGIN=$(curl -sf -X POST "$API/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}")
TOKEN=$(echo "$LOGIN" | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
AUTH="Authorization: Bearer $TOKEN"

echo "==> site/router/package"
SITE=$(curl -sf -X POST "$API/v1/sites" -H "$AUTH" -H 'Content-Type: application/json' -d "{\"name\":\"P3 Site ${SUF}\"}")
SITE_ID=$(echo "$SITE" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')
ROUTER=$(curl -sf -X POST "$API/v1/routers" -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"site_id\":\"$SITE_ID\",\"name\":\"P3 AP ${SUF}\",\"portal_slug\":\"$SLUG\",\"enforcement_mode\":\"radius\"}")
echo "$ROUTER" | python3 -c 'import sys,json; json.load(sys.stdin)["id"]'
PKG=$(curl -sf -X POST "$API/v1/packages" -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"name\":\"Voucher Hour ${SUF}\",\"service_type\":\"hotspot\",\"price_kobo\":50000,\"duration_sec\":3600,\"rate_limit\":\"2M/5M\",\"shared_users\":1}")
PKG_ID=$(echo "$PKG" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')

echo "==> agent + topup"
AGENT=$(curl -sf -X POST "$API/v1/agents" -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"name\":\"Cashier One\",\"phone\":\"$PHONE\",\"pin\":\"$PIN\"}")
AGENT_ID=$(echo "$AGENT" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')
curl -sf -X POST "$API/v1/agents/$AGENT_ID/wallet/topup" -H "$AUTH" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: topup-p3-${SUF}" \
  -d "{\"amount_kobo\":500000,\"idempotency_key\":\"topup-p3-${SUF}\"}" | grep -q wallet_balance

echo "==> agent login + issue vouchers"
ALOGIN=$(curl -sf -X POST "$API/v1/auth/agent/login" -H 'Content-Type: application/json' \
  -d "{\"phone\":\"$PHONE\",\"pin\":\"$PIN\"}")
ATOKEN=$(echo "$ALOGIN" | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
BATCH=$(curl -sf -X POST "$API/v1/agents/$AGENT_ID/vouchers/batches" \
  -H "Authorization: Bearer $ATOKEN" -H 'Content-Type: application/json' -H "Idempotency-Key: batch-p3-${SUF}" \
  -d "{\"package_id\":\"$PKG_ID\",\"quantity\":3,\"unit_price_kobo\":50000,\"idempotency_key\":\"batch-p3-${SUF}\"}")
CODE=$(echo "$BATCH" | python3 -c 'import sys,json; print(json.load(sys.stdin)["vouchers"][0]["code"])')
echo "code=$CODE"
echo "$BATCH" | python3 -c 'import sys,json; d=json.load(sys.stdin); assert d["print"]["lines"]; print("print payload ok")'

echo "==> redeem voucher"
curl -sf -X POST "$API/v1/portal/redeem" -H 'Content-Type: application/json' \
  -d "{\"code\":\"$CODE\",\"router_slug\":\"$SLUG\"}" | grep -q entitlement_id

echo "==> expense + pnl"
curl -sf -X POST "$API/v1/expenses" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"category":"electricity_fuel","title":"Generator diesel","amount_kobo":2500000,"expense_date":"2026-08-01"}' >/dev/null
PNL=$(curl -sf "$API/v1/reports/pnl" -H "$AUTH")
echo "$PNL" | python3 -c 'import sys,json; d=json.load(sys.stdin); assert "profit_kobo" in d; print(d)'

echo ""
echo "Phase 3 demo PASSED"
