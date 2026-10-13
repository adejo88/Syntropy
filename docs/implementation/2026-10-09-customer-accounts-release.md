# Customer accounts: first release

Date: 2026-10-09. Scope: R1 of the [implementation plan](2026-10-09-self-service-customer-accounts-plan.md). Decision: [ADR 0015](../adr/0015-customer-account-ownership.md).

## Delivered

- Captive portal account entry and `/p/[slug]/account`: phone/password registration, login, logout, plans and purchase history, network usage freshness, reconnect, session management, password changes, support reset, data export and account closure. Guest purchases and voucher entry remain available.
- Separate customer identities, Argon2id password hashes, revocable opaque sessions, CSRF/Origin checks, database rate limits, trusted-proxy handling, bounded hashing and an offline password blocklist. No email/SMS/OTP integration is required.
- Explicit tenant-scoped ownership on orders/grants, inherited transactionally for direct payments and grace. Voucher redemption belongs to the signed-in redeemer.
- One-time capability claims for new guest direct checkouts. Legacy phone/restore/handoff/spent-voucher paths cannot claim accounts or bypass owned-grant authentication.
- Owner/admin support lookup, recovery, block/unblock and rollout settings. Account events join the existing tamper-evident audit stream without using operator UUID columns.
- Bounded expired-session/capability cleanup and a forward fix for concurrent audit sequence allocation.

## Operational configuration

1. Deploy migrations **000050** and **000051** with the account-aware API and worker. They are additive. Their down migrations deliberately refuse unsafe rollback to anonymous ownership semantics. No historical phone matches or balances are backfilled.
2. Serve the portal over HTTPS. Set `SYNTROPY_PUBLIC_PORTAL_BASE` to the exact customer-facing origin (including any nondefault port). `SYNTROPY_API_PROXY_TARGET` routes the Next `/v1` proxy to Core. Browser account requests use the web origin even when the legacy public API variable points elsewhere.
3. When behind a reverse proxy, set `SYNTROPY_CUSTOMER_TRUSTED_PROXY_CIDRS` to **only the actual proxy address ranges**. Empty ignores forwarding headers and applies the IP budget to the socket peer. Do not broadly trust the whole internet. A trusted chain is read right-to-left; client-supplied prefixes do not override the observed peer.
4. Both registration and new account purchases start **off per organization**. An owner/admin uses `PUT /v1/orgs/me/customer-account-settings` with both `registration_enabled` and `purchases_enabled` booleans. Disabling these stops new acquisition while retaining existing login, owned-plan reconnect and asynchronous fulfillment. Customer signup does not change operator signup policy.
5. Keep the account-aware guards deployed during any rollback. Disabling new registration/purchases is the safe first response to a rollout problem.

Authentication defaults: 7-day idle / 30-day absolute session lifetime, at most 5 live sessions, 5 failed password attempts per account per 15 minutes, 120 attempts per observed IP per organization per 15 minutes, and 4 concurrent Argon2 computations per API process. Hashing uses 19 MiB, two iterations and one lane. Tune source-IP budgets and benchmark hashing against the actual venue/proxy topology before broad rollout.

## Support and privacy

- `GET /v1/orgs/me/customer-accounts?phone=...` finds an account only in the operator's organization. This lookup is not ownership evidence.
- `POST /v1/orgs/me/customer-accounts/{accountId}/support` accepts `action` (`recovery`, `block`, `unblock`) and a documented `evidence_reference`. Require an independently reviewed case; do not reset on phone, MAC, public payment reference or spent code alone. Recovery returns a confidential code once for offline handover, valid for 15 minutes. If evidence is insufficient, refuse recovery.
- Customers enter that code in “Forgot password?” and choose their own new password. The prior password/session is never disclosed. Existing sessions are revoked on issuance and completion.
- Blocking account login does not imply kicking an existing network session. Use the existing entitlement revoke/kick operation when access must be terminated.
- Export is a bounded streaming NDJSON download, rather than the planned asynchronous export job. It has a 30-second deadline, no fixed row-count truncation, excludes credentials/capabilities, and ends with `{"export_complete":true}`. An interrupted file without the marker is incomplete and must be retried. Export requires recent password confirmation and is limited to three requests per 15 minutes. The audit lock is released before streaming.
- Closure blocks active grants and unresolved money. An expired unpaid checkout may be disregarded only after the existing 30-day reconciliation window. Closure clears the account's phone/password and revokes sessions; immutable financial and audit facts remain subject to their existing retention policy. It cannot erase another CRM person merely because their phone matches.

## Validation

The account integration suite creates/migrates only a database explicitly supplied by `CUSTOMER_ACCOUNTS_TEST_DATABASE_URL` whose name ends in `_test`. CI provisions this database before running the complete API suite and sets `FINANCE_TEST_DATABASE_URL` too, so finance integration coverage is not silently skipped.

Tests cover competing claims and replay, late fulfillment ownership, tenant constraints, duplicate signup, CSRF/Origin checks, expired cookies, password revocation, session expiry, support reset single use, closure blockers, stable pagination, anonymous legacy-restore refusal, cross-process rate limits, proxy-header spoofing, concurrent payment delivery, voucher redeemer ownership and audit-chain ordering. Frontend transport tests cover same-origin cookies, CSRF and refusal to downgrade an invalid session into a guest purchase.

Browser checks use mocked API responses to exercise signup, account-plan rendering, sign-out, 390px mobile overflow and desktop layout. These are UI checks; they do not replace real router/provider acceptance.

Local results: the complete Go suite passed with both account and finance integration databases enabled; `go vet` passed. Frontend tests, TypeScript checking, the production build and lint on the new account files passed. Repository-wide ESLint still reports 14 existing errors across the buy/stats pages, provisioning page, credentials/session/voucher components, theme toggle and animation helpers; these are not silently treated as a passing global check. Both OpenAPI copies parse and remain identical.

Before enabling a production canary, verify HTTPS cookies in Android/iOS captive assistants and normal browsers; login without internet entitlement; walled-garden access to the portal/API/payment pages; callback into a different browser; real purchase/webhook retries; voucher gifting; reconnect to the configured NAS; already-active device/concurrency limits; quota/FUP reporting; account blocking versus network revocation; and the venue's expected peak login rate. Production deployment and these physical-device checks have not been performed by this change.

## Later releases

R2 wallet funding, purchases from balance, paid time/data changes, validated multi-session CoA handling and reconciliation remain unimplemented. R3 renewal schedules and reusable card charging also remain unimplemented. The legacy customer wallet is not exposed to accounts or silently migrated. Do not enable wallet or renewal based on the presence of account credentials.

The [deferred wallet and renewal implementation handoff](2026-10-09-customer-accounts-deferred-wallet-renewals.md) records the code entry points, blockers, CA-11–18 delivery sequence, acceptance gates and legacy-wallet isolation rules. Use it when resuming these phases; no wallet/renewal capability is enabled by this R1 runbook.
