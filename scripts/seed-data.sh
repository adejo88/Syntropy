#!/usr/bin/env bash
# ==============================================================================
# Syntropy Full Development & Testing Seed Script
# ==============================================================================
# Idempotent bootstrap for captive portal, data packages, payment providers,
# vouchers, customer accounts, and venue branding.
# ==============================================================================
set -euo pipefail

API_BASE="${SYNTROPY_PUBLIC_API_BASE:-http://localhost:8088}"
POSTGRES_CONTAINER="${POSTGRES_CONTAINER:-syntropy-dev-postgres}"
SUPERUSER="${POSTGRES_SUPERUSER:-postgres}"
DB_NAME="${POSTGRES_DB:-syntropy}"

ADMIN_EMAIL="admin@syntropy.local"
ADMIN_PASSWORD="AdminPassword123!"
ADEJO_EMAIL="adejo88@gmail.com"

# Password hash for "AdminPassword123!" (bcrypt cost 10)
BCRYPT_HASH='$2a$10$CuJeeYQChY7KtnNZbubNrebPdnhofl4FXqdlu0DIzkvmFZKPj4l7u'

echo "================================================================="
echo "  SYNTROPY: Seeding Full Test Data"
echo "================================================================="

# Helper to run SQL in postgres container
run_sql() {
  local sql="$1"
  docker exec -i "$POSTGRES_CONTAINER" psql -U "$SUPERUSER" -d "$DB_NAME" -v ON_ERROR_STOP=1 <<< "$sql"
}

# 1. Verify API is reachable
echo "==> 1. Checking API health at $API_BASE/healthz..."
if ! curl -sf "$API_BASE/healthz" > /dev/null; then
  echo "ERROR: API is not reachable at $API_BASE. Ensure docker containers are running."
  exit 1
fi
echo "    API is healthy."

# 2. Synchronize Organizations and Admin Memberships
echo "==> 2. Synchronizing organizations and admin credentials..."
run_sql "
-- Ensure both users exist with password 'AdminPassword123!'
INSERT INTO users (id, email, password_hash, display_name)
VALUES ('152b10ec-897d-4b53-bac5-0cf5893ddd79', '$ADMIN_EMAIL', '$BCRYPT_HASH', 'Dev Admin')
ON CONFLICT (email) DO UPDATE SET password_hash = '$BCRYPT_HASH', display_name = 'Dev Admin';

INSERT INTO users (id, email, password_hash, display_name)
VALUES ('9a7b45d8-e98a-489a-bfd7-6f5f476bc511', '$ADEJO_EMAIL', '$BCRYPT_HASH', 'Sulaiman Muhammad')
ON CONFLICT (email) DO UPDATE SET password_hash = '$BCRYPT_HASH', display_name = 'Sulaiman Muhammad';

-- Grant both users owner roles across both organizations
INSERT INTO org_members (org_id, user_id, role, status)
VALUES ('6ef93376-391b-4fa1-aabb-f7a394844828', '152b10ec-897d-4b53-bac5-0cf5893ddd79', 'owner', 'active')
ON CONFLICT (org_id, user_id) DO UPDATE SET role = 'owner', status = 'active';

INSERT INTO org_members (org_id, user_id, role, status)
VALUES ('d5492fc2-0ecf-4a8a-ba5e-dec79738550e', '152b10ec-897d-4b53-bac5-0cf5893ddd79', 'owner', 'active')
ON CONFLICT (org_id, user_id) DO UPDATE SET role = 'owner', status = 'active';

INSERT INTO org_members (org_id, user_id, role, status)
VALUES ('d5492fc2-0ecf-4a8a-ba5e-dec79738550e', '9a7b45d8-e98a-489a-bfd7-6f5f476bc511', 'owner', 'active')
ON CONFLICT (org_id, user_id) DO UPDATE SET role = 'owner', status = 'active';

-- Enable Customer Account self-service
INSERT INTO customer_account_settings (org_id, registration_enabled, purchases_enabled)
VALUES ('d5492fc2-0ecf-4a8a-ba5e-dec79738550e', true, true)
ON CONFLICT (org_id) DO UPDATE SET registration_enabled = true, purchases_enabled = true;

INSERT INTO customer_account_settings (org_id, registration_enabled, purchases_enabled)
VALUES ('6ef93376-391b-4fa1-aabb-f7a394844828', true, true)
ON CONFLICT (org_id) DO UPDATE SET registration_enabled = true, purchases_enabled = true;
"

# 3. Configure Venue Branding and Routers
echo "==> 3. Configuring venue branding and router statuses..."
run_sql "
-- Update Syntropy Bauchi Park (Router 'main')
UPDATE sites SET
  name = 'Syntropy Bauchi Park',
  branding = '{
    \"tagline\": \"High-Speed Campus & Park Wi‑Fi\",
    \"welcome_message\": \"Welcome to Syntropy Bauchi Park\",
    \"primary_color\": \"#22D3EE\",
    \"accent_color\": \"#22D3EE\",
    \"theme_preset\": \"syntropy\",
    \"show_logo\": true,
    \"show_ndpa_badge\": true,
    \"support_phone\": \"+234 803 123 4567\",
    \"support_whatsapp\": \"+234 803 123 4567\",
    \"announcement_banner\": \"⚡ High-speed fiber connectivity active. Select a plan or enter your counter voucher.\",
    \"location_note\": \"Bauchi Central Park, Sector 4, Opposite Tech Hub\",
    \"enable_online_payment\": true,
    \"default_tab\": \"voucher\"
  }'::jsonb,
  updated_at = NOW()
WHERE id = '5cb51446-a377-4015-a141-5723edd53c7d';

-- Update Dev Site (Routers 'park' & 'dev-test')
UPDATE sites SET
  name = 'Syntropy Dev Lab',
  branding = '{
    \"tagline\": \"Testing & Development Environment\",
    \"welcome_message\": \"Welcome to Syntropy Lab\",
    \"primary_color\": \"#0F172A\",
    \"accent_color\": \"#0F172A\",
    \"theme_preset\": \"stealth\",
    \"show_logo\": true,
    \"show_ndpa_badge\": true,
    \"support_phone\": \"+234 802 987 6543\",
    \"support_whatsapp\": \"+234 802 987 6543\",
    \"announcement_banner\": \"🧪 Lab testing environment. Active test routers: park & dev-test.\",
    \"location_note\": \"Syntropy Hardware Lab, Bench 2\",
    \"enable_online_payment\": true,
    \"default_tab\": \"voucher\"
  }'::jsonb,
  updated_at = NOW()
WHERE id = '16358cf4-a8d7-484c-a42d-4d57edab711e';

-- Ensure routers are online and active
UPDATE routers SET status = 'online', updated_at = NOW() WHERE portal_slug IN ('main', 'park', 'dev-test');
"

# 4. Configure Payment Providers via API
echo "==> 4. Configuring payment providers (Paystack, Monnify, OPay)..."
login_and_configure_gateways() {
  local email="$1"
  local token
  token=$(curl -sf -X POST "$API_BASE/v1/auth/login" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"$email\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .access_token)

  # Paystack
  curl -sf -X PUT "$API_BASE/v1/orgs/me/payment-providers/paystack" \
    -H "Authorization: Bearer $token" \
    -H "Content-Type: application/json" \
    -d '{"public_key":"pk_test_syntropy_dev_public_key","secret":"sk_test_syntropy_dev_secret_key","enabled":true,"environment":"test"}' > /dev/null

  # Monnify
  curl -sf -X PUT "$API_BASE/v1/orgs/me/payment-providers/monnify" \
    -H "Authorization: Bearer $token" \
    -H "Content-Type: application/json" \
    -d '{"api_key":"MK_TEST_SYNTROPY12345","secret_key":"SK_TEST_SYNTROPY67890","contract_code":"9876543210","enabled":true,"environment":"test"}' > /dev/null

  # OPay
  curl -sf -X PUT "$API_BASE/v1/orgs/me/payment-providers/opay" \
    -H "Authorization: Bearer $token" \
    -H "Content-Type: application/json" \
    -d '{"public_key":"OPAYPUB1234567890","secret_key":"OPAYSEC1234567890","merchant_id":"2561234567890","enabled":true,"environment":"test"}' > /dev/null
}

login_and_configure_gateways "$ADMIN_EMAIL"
login_and_configure_gateways "$ADEJO_EMAIL"
echo "    Payment providers configured for both organizations."

# 5. Seed Comprehensive Packages Catalog
echo "==> 5. Seeding packages catalog across all categories..."
seed_packages_sql() {
  local org_id="$1"
  run_sql "
  -- 1. HOURLY
  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', '1 Hour Fast Surf', 'hotspot', 10000, 3600, 1073741824, '10M/10M', 1, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 10000, duration_sec = 3600, data_bytes = 1073741824, rate_limit = '10M/10M', shared_users = 1, active = true;

  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', '3 Hours Power Pass', 'hotspot', 25000, 10800, 3221225472, '15M/15M', 1, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 25000, duration_sec = 10800, data_bytes = 3221225472, rate_limit = '15M/15M', shared_users = 1, active = true;

  -- 2. DAILY
  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', '24 Hours Unlimited', 'hotspot', 50000, 86400, NULL, '15M/15M', 2, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 50000, duration_sec = 86400, data_bytes = NULL, rate_limit = '15M/15M', shared_users = 2, active = true;

  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', 'Day Pass (5 GB)', 'hotspot', 40000, 86400, 5368709120, '20M/20M', 1, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 40000, duration_sec = 86400, data_bytes = 5368709120, rate_limit = '20M/20M', shared_users = 1, active = true;

  -- 3. WEEKLY
  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', '7 Days Unlimited Pro', 'hotspot', 250000, 604800, NULL, '25M/25M', 3, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 250000, duration_sec = 604800, data_bytes = NULL, rate_limit = '25M/25M', shared_users = 3, active = true;

  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', 'Weekly Flex (20 GB)', 'hotspot', 180000, 604800, 21474836480, '20M/20M', 2, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 180000, duration_sec = 604800, data_bytes = 21474836480, rate_limit = '20M/20M', shared_users = 2, active = true;

  -- 4. MONTHLY
  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', '30 Days Unlimited Max', 'hotspot', 800000, 2592000, NULL, '30M/30M', 5, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 800000, duration_sec = 2592000, data_bytes = NULL, rate_limit = '30M/30M', shared_users = 5, active = true;

  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', 'Monthly Starter (50 GB)', 'hotspot', 500000, 2592000, 53687091200, '25M/25M', 3, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 500000, duration_sec = 2592000, data_bytes = 53687091200, rate_limit = '25M/25M', shared_users = 3, active = true;

  -- 5. BROADBAND
  INSERT INTO packages (org_id, name, service_type, price_kobo, duration_sec, data_bytes, rate_limit, shared_users, active)
  VALUES ('$org_id', 'Weekend Binge (48 Hours)', 'hotspot', 120000, 172800, 32212254720, '35M/35M', 2, true)
  ON CONFLICT (org_id, name, service_type) DO UPDATE SET
    price_kobo = 120000, duration_sec = 172800, data_bytes = 32212254720, rate_limit = '35M/35M', shared_users = 2, active = true;
  "
}

seed_packages_sql "d5492fc2-0ecf-4a8a-ba5e-dec79738550e"
seed_packages_sql "6ef93376-391b-4fa1-aabb-f7a394844828"
echo "    Packages seeded for both organizations."

# 6. Seed Predictable Test Vouchers
echo "==> 6. Seeding predictable Crockford test vouchers..."
seed_predictable_vouchers() {
  local org_id="$1"
  run_sql "
  -- 1. Unused 24 Hours Unlimited voucher: SYN24-DAILY
  DELETE FROM vouchers WHERE org_id = '$org_id' AND code_hint = 'SYN****LY';
  INSERT INTO vouchers (
    org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, expires_at, status
  ) VALUES (
    '$org_id', sha256('SYN24DAILY'::bytea), false, 'SYN****LY',
    (SELECT jsonb_build_object(
      'id', id, 'name', name, 'service_type', service_type,
      'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
      'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
    ) FROM packages WHERE org_id = '$org_id' AND name = '24 Hours Unlimited' LIMIT 1),
    50000, NOW() + interval '90 days', 'unused'
  );

  -- 2. Unused 1 Hour Fast Surf voucher: TEST1-HOURL
  DELETE FROM vouchers WHERE org_id = '$org_id' AND code_hint = 'TES****RL';
  INSERT INTO vouchers (
    org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, expires_at, status
  ) VALUES (
    '$org_id', sha256('TEST1HOURL'::bytea), false, 'TES****RL',
    (SELECT jsonb_build_object(
      'id', id, 'name', name, 'service_type', service_type,
      'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
      'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
    ) FROM packages WHERE org_id = '$org_id' AND name = '1 Hour Fast Surf' LIMIT 1),
    10000, NOW() + interval '90 days', 'unused'
  );

  -- 3. Unused 7 Days Unlimited Pro voucher: WEEK7-PRO99
  DELETE FROM vouchers WHERE org_id = '$org_id' AND code_hint = 'WEE****99';
  INSERT INTO vouchers (
    org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, expires_at, status
  ) VALUES (
    '$org_id', sha256('WEEK7PRO99'::bytea), false, 'WEE****99',
    (SELECT jsonb_build_object(
      'id', id, 'name', name, 'service_type', service_type,
      'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
      'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
    ) FROM packages WHERE org_id = '$org_id' AND name = '7 Days Unlimited Pro' LIMIT 1),
    250000, NOW() + interval '90 days', 'unused'
  );

  -- 4. Unused 30 Days Unlimited Max voucher: MONTH-MAX01
  DELETE FROM vouchers WHERE org_id = '$org_id' AND code_hint = 'MON****01';
  INSERT INTO vouchers (
    org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, expires_at, status
  ) VALUES (
    '$org_id', sha256('MONTHMAX01'::bytea), false, 'MON****01',
    (SELECT jsonb_build_object(
      'id', id, 'name', name, 'service_type', service_type,
      'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
      'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
    ) FROM packages WHERE org_id = '$org_id' AND name = '30 Days Unlimited Max' LIMIT 1),
    800000, NOW() + interval '90 days', 'unused'
  );

  -- 5. Expired voucher for testing validation: EXPIR-VOUCH
  DELETE FROM vouchers WHERE org_id = '$org_id' AND code_hint = 'EXP****CH';
  INSERT INTO vouchers (
    org_id, code_hash, code_hash_keyed, code_hint, package_snapshot, price_kobo, expires_at, status
  ) VALUES (
    '$org_id', sha256('EXPIRVOUCH'::bytea), false, 'EXP****CH',
    (SELECT jsonb_build_object(
      'id', id, 'name', name, 'service_type', service_type,
      'price_kobo', price_kobo, 'list_price_kobo', price_kobo, 'duration_sec', duration_sec,
      'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users
    ) FROM packages WHERE org_id = '$org_id' AND name = '1 Hour Fast Surf' LIMIT 1),
    10000, NOW() - interval '1 day', 'unused'
  );
  "
}

seed_predictable_vouchers "d5492fc2-0ecf-4a8a-ba5e-dec79738550e"
seed_predictable_vouchers "6ef93376-391b-4fa1-aabb-f7a394844828"
echo "    Predictable test vouchers seeded."

# 7. Seed Test Customer Account
echo "==> 7. Seeding test customer and wallet balance..."
run_sql "
-- Customer in Syntropy WIFI
INSERT INTO customers (id, org_id, phone, name, email, status, balance_kobo)
VALUES (
  'e7f5309d-e435-420a-9d04-1293a9c79e61',
  'd5492fc2-0ecf-4a8a-ba5e-dec79738550e',
  '08031234567',
  'Aliyu Musa',
  'aliyu.musa@example.com',
  'active',
  500000
)
ON CONFLICT (org_id, phone) DO UPDATE SET
  name = 'Aliyu Musa',
  email = 'aliyu.musa@example.com',
  balance_kobo = 500000,
  status = 'active';

-- Customer account credential (password: 'Password123!')
INSERT INTO customer_accounts (id, org_id, phone, password_hash, status)
VALUES (
  'e7f5309d-e435-420a-9d04-1293a9c79e61',
  'd5492fc2-0ecf-4a8a-ba5e-dec79738550e',
  '08031234567',
  '$BCRYPT_HASH',
  'active'
)
ON CONFLICT (org_id, phone) DO UPDATE SET
  password_hash = '$BCRYPT_HASH',
  status = 'active';
"
echo "    Customer account seeded."

# 8. Generate Fresh Batch via Official API
echo "==> 8. Generating dynamic voucher batch via API..."
TOKEN=$(curl -sf -X POST "$API_BASE/v1/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$ADEJO_EMAIL\",\"password\":\"$ADMIN_PASSWORD\"}" | jq -r .access_token)

PKG_DAILY_ID=$(curl -sf "$API_BASE/v1/portal/main/packages" | jq -r '.items[] | select(.name=="24 Hours Unlimited") | .id')

if [[ -n "$PKG_DAILY_ID" && "$PKG_DAILY_ID" != "null" ]]; then
  BATCH_RES=$(curl -sf -X POST "$API_BASE/v1/vouchers/batches" \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" \
    -d "{\"package_id\":\"$PKG_DAILY_ID\",\"quantity\":3,\"unit_price_kobo\":50000}")
  echo "    Generated Batch: $(echo "$BATCH_RES" | jq -r .batch_id)"
  echo "    Fresh Codes: $(echo "$BATCH_RES" | jq -r '.vouchers[].code' | tr '\n' ' ')"
fi

echo ""
echo "================================================================="
echo "  SEEDING COMPLETE! Full Testing Credentials:"
echo "================================================================="
echo "  [Portal URLs]"
echo "  - Syntropy Bauchi Park:  http://localhost:3000/p/main"
echo "  - Buy Data Page:         http://localhost:3000/p/main/buy"
echo "  - Dev Lab Portal:        http://localhost:3000/p/park"
echo ""
echo "  [Predictable Test Vouchers for /p/main]"
echo "  - 24 Hours Unlimited:    SYN24-DAILY"
echo "  - 1 Hour Fast Surf:      TEST1-HOURL"
echo "  - 7 Days Unlimited Pro:  WEEK7-PRO99"
echo "  - 30 Days Max:           MONTH-MAX01"
echo "  - Expired Code (Test):   EXPIR-VOUCH"
echo ""
echo "  [Customer Account Access]"
echo "  - Phone:                 08031234567"
echo "  - Password:              AdminPassword123!"
echo "  - Seeded Wallet Balance: ₦5,000"
echo ""
echo "  [Admin Dashboard Login]"
echo "  - Email:                 admin@syntropy.local OR adejo88@gmail.com"
echo "  - Password:              AdminPassword123!"
echo "================================================================="
