# Syntropy Local Development & Testing Cheat Sheet

This guide provides test accounts, sample voucher codes, payment provider configurations, and portal URLs configured for local testing.

---

## 1. Quick Re-Seed Command

To reset and re-seed the environment with full test data at any time, run:

```bash
./scripts/seed-data.sh
```
or from `apps/web`:
```bash
npm run seed
```

---

## 2. Captive Portal Testing URLs

| Location / Venue | Route | Description |
| :--- | :--- | :--- |
| **Syntropy Bauchi Park (Voucher Gate)** | `http://localhost:3000/p/main` | Clean voucher redemption gateway with "Buy Data Plan" action card |
| **Syntropy Bauchi Park (Data Plans Catalog)** | `http://localhost:3000/p/main/buy` | Full catalog with category filter tabs and bottom-sheet checkout |
| **Syntropy Dev Lab** | `http://localhost:3000/p/park` | Secondary venue with stealth theme preset |

---

## 3. Predictable Test Voucher Codes

Use these codes on `http://localhost:3000/p/main` (case-insensitive, Crockford-normalized):

| Code | Plan Details | Price | Expected Behavior |
| :--- | :--- | :--- | :--- |
| `SYN24-DAILY` | 24 Hours Unlimited · 2 Devices | ₦500 | Connects immediately, provisions RADIUS, returns session restore token |
| `TEST1-HOURL` | 1 Hour Fast Surf · 1 GB · 1 Device | ₦100 | Connects immediately for 1 hour |
| `WEEK7-PRO99` | 7 Days Unlimited Pro · 3 Devices | ₦2,500 | Connects immediately for 7 days |
| `MONTH-MAX01` | 30 Days Unlimited Max · 5 Devices | ₦8,000 | Connects immediately for 30 days |
| `EXPIR-VOUCH` | Expired Test Voucher | ₦100 | Tests expired voucher feedback |

> **Note on Session Restoration:** If you re-enter `SYN24-DAILY` after redeeming it, the portal will restore your active session without consuming a new code (`restored: true`).

---

## 4. Data Packages Catalog (5 Categories)

Available on `/p/main/buy` with filter tabs:

1. **HOURLY**:
   - `1 Hour Fast Surf` — ₦100 · 3,600s · 1 GB quota · 10M/10M
   - `3 Hours Power Pass` — ₦250 · 10,800s · 3 GB quota · 15M/15M
2. **DAILY**:
   - `24 Hours Unlimited` (Best Value ★) — ₦500 · 86,400s · Unlimited · 2 Devices
   - `Day Pass (5 GB)` — ₦400 · 86,400s · 5 GB quota · 20M/20M
3. **WEEKLY**:
   - `7 Days Unlimited Pro` — ₦2,500 · 604,800s · Unlimited · 3 Devices
   - `Weekly Flex (20 GB)` — ₦1,800 · 604,800s · 20 GB quota · 2 Devices
4. **MONTHLY**:
   - `30 Days Unlimited Max` — ₦8,000 · 2,592,000s · Unlimited · 5 Devices
   - `Monthly Starter (50 GB)` — ₦5,000 · 2,592,000s · 50 GB quota · 3 Devices
5. **BROADBAND**:
   - `Weekend Binge (48 Hours)` — ₦1,200 · 172,800s · 30 GB quota · 2 Devices

---

## 5. Payment Gateways (Mock Mode)

All three payment providers are enabled and configured in test mode:

- **Paystack**: `pk_test_syntropy_dev_public_key`
- **Monnify**: `MK_TEST_SYNTROPY12345` (Contract Code: `9876543210`)
- **OPay**: `OPAYPUB1234567890` (Merchant ID: `2561234567890`)

Tapping **"PAY & CONNECT"** on any plan opens the bottom sheet with all three providers available.

---

## 6. Customer Account & Self-Service

| Role / Function | Phone Number | Password | Seeded Balance |
| :--- | :--- | :--- | :--- |
| **Test Customer** | `08031234567` | `AdminPassword123!` | ₦5,000 (500,000 kobo) |

Use this in the "Customer Account Access" entry at the bottom of the portal.

---

## 7. Admin Dashboard Accounts

| Email | Password | Role | Organizations |
| :--- | :--- | :--- | :--- |
| `admin@syntropy.local` | `AdminPassword123!` | Owner | `Dev Test Hotspot`, `Syntropy WIFI` |
| `adejo88@gmail.com` | `AdminPassword123!` | Owner | `Syntropy WIFI` |

Log in at `http://localhost:3000/login` to access the full operator console.
