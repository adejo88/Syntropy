# ADR 0015: Customer accounts own purchases explicitly

- Status: Implemented for the first customer-account release; production activation requires the captive-device checks in the rollout runbook.
- Date: 2026-10-09
- Context: [Implementation plan](../implementation/2026-10-09-self-service-customer-accounts-plan.md), ADRs 0005, 0006, 0012, 0013 and 0014.

Customers register and sign in from `/p/[slug]/account` with a Nigerian phone number and password. The phone is an unverified login identifier. No email, SMS, OTP, or contact-based password reset is required. Existing operator identities, phone-keyed CRM rows and legacy wallet balances remain separate.

A customer session is a random 256-bit opaque cookie; only its SHA-256 digest is stored. The cookie is Secure, HttpOnly, host-only, SameSite=Lax, and unavailable to JavaScript. Browser calls use the same-origin Next proxy. Mutations require a session-bound CSRF token, JSON and the configured portal Origin. Passwords use salted Argon2id with NFC normalization, a 15–128 character policy, an offline common-password blocklist and bounded concurrent hashing. Throttles are shared in PostgreSQL and identify phones with a per-organization HMAC.

New authenticated orders explicitly store the customer account ID. A database trigger copies that owner into direct-payment and grace grants inside the fulfillment transaction. Voucher redemption stores the redeemer as the grant owner, independently of the purchaser. Ownership cannot be transferred or inferred from a phone, MAC, CRM record, public payment reference or spent voucher. Composite foreign keys enforce organization isolation.

Only newly issued guest direct checkouts create an account-claim capability. Its random secret is returned once and its digest expires after 24 hours. Claim locks the order before its grants, consumes the capability and attaches existing grants atomically; later fulfillment inherits the same owner. Same-owner retries are safe. Legacy restore and handoff tokens never become claim or reset proof.

Every public credential-reveal/rebind path checks ownership before handling an owned grant. Background provider verification remains independent of browser authentication. Account reconnect returns only an eligible per-entitlement network secret. The account password and session cookie never reach the router. Account sign-out does not terminate already authenticated network access; network revocation remains an explicit operator action.

Owner/admin support can issue a 15-minute, single-use reset capability after documenting independent ownership evidence. Knowing the phone, MAC or public receipt reference is insufficient. Staff never choose or retrieve the customer's new password. Reset, password change, block and closure revoke sessions. Closure refuses unresolved orders and active grants, clears the account password and phone, and preserves owned transaction/audit records. An expired unpaid order remains unresolved throughout the existing 30-day payment reconciliation window.

Customer audit actors use `actor_type=customer` and `metadata.customer_account_id`, already covered by the canonical audit-chain payload. Customer UUIDs never enter the operator-user foreign key. This deliberately avoids rewriting historical chain payloads or adding an unhashed actor field.

Wallet funding, paid entitlement changes, recurring schedules and card charging are later releases from the plan. This migration does not expose or spend the legacy CRM wallet and excludes owned grants from the legacy phone-based renewal worker.
