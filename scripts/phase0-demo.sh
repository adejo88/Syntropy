#!/usr/bin/env bash
# Phase 0 exit demo: org CRUD + encrypted credential store
set -euo pipefail

API="${SYNTROPY_PUBLIC_API_BASE:-http://localhost:8080}"
EMAIL="owner+demo@lab.syntropy.io"
PASS="correct-horse-battery"

echo "==> healthz"
curl -sf "$API/healthz" | grep -q ok
echo "ok"

echo "==> readyz"
curl -sf "$API/readyz" | grep -q ready
echo "ok"

echo "==> create org"
CREATE=$(curl -sf -X POST "$API/v1/orgs" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"Plateau Fiber Lab\",\"owner_email\":\"$EMAIL\",\"owner_password\":\"$PASS\"}")
echo "$CREATE" | grep -q Plateau
ORG_ID=$(echo "$CREATE" | python3 -c 'import sys,json; print(json.load(sys.stdin)["id"])')
echo "org_id=$ORG_ID"

echo "==> login"
LOGIN=$(curl -sf -X POST "$API/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}")
TOKEN=$(echo "$LOGIN" | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
echo "token acquired"

echo "==> get org me"
curl -sf "$API/v1/orgs/me" -H "Authorization: Bearer $TOKEN" | grep -q "$ORG_ID"

echo "==> put paystack (secret must never re-display)"
PUT=$(curl -sf -X PUT "$API/v1/orgs/me/paystack" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"public_key":"pk_test_abc123","secret":"sk_test_secret_never_logged"}')
echo "$PUT" | grep -q pk_test_abc123
echo "$PUT" | grep -q webhook_url
if echo "$PUT" | grep -q sk_test; then
  echo "FAIL: secret leaked in response" >&2
  exit 1
fi
echo "paystack stored (masked)"

echo "==> get paystack masked"
GET=$(curl -sf "$API/v1/orgs/me/paystack" -H "Authorization: Bearer $TOKEN")
echo "$GET" | grep -q pk_test_abc123
if echo "$GET" | grep -q sk_test; then
  echo "FAIL: secret leaked on GET" >&2
  exit 1
fi

echo "==> put comms"
curl -sf -X PUT "$API/v1/orgs/me/comms" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"termii_api_key":"termii_secret","termii_sender_id":"Syntropy"}' | grep -q termii_configured

echo ""
echo "Phase 0 demo PASSED — org CRUD + encrypted credential store"
