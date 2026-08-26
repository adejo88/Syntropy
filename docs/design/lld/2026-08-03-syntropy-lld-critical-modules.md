# Low-Level Design (LLD) — Critical Modules

# Syntropy — Modules Engineers Implement First

| Field | Value |
| :--- | :--- |
| **Document type** | Low-Level Design (LLD) — Critical Modules |
| **Product** | **Syntropy** |
| **Version** | `1.0.0` |
| **Status** | Draft for Phase 0–3 implementation kickoff |
| **Date** | 2026-08-03 |
| **Author** | Engineering |
| **SDLC position** | After HLD; before / alongside first implementation PRs |
| **Primary requirements** | `docs/prd/2026-08-03-syntropy-prd.md` (v1.0.0) |
| **Interface authority** | `docs/design/2026-08-03-syntropy-hld-interface-spec.md` (v1.2.0) |
| **Schema / RADIUS maps** | `docs/2026-08-01-syntropy-system-redesign.md` (v4.1.0) |
| **Hosts** | `api.syntropy.io` · `gate.syntropy.io` · `app.syntropy.io` · `radius.syntropy.io` |

**Audience:** Go and Next.js engineers implementing packages under `services/api` and `apps/web`. This LLD freezes **package layout, public Go interfaces, algorithms, concurrency, failure handling, and required tests** for the modules that land first.

**Normative constraints (do not re-decide here):**

- Go API is the sole service façade; Next.js never holds secrets or writes RADIUS.
- Money is **int64 kobo**; package price/duration from **immutable snapshot**.
- Webhooks **ACK fast**; side effects via **transactional outbox**.
- Hotspot identity is `e_<entitlement_uuid>`; MAC is session binding only.
- CoA/DM only via **hub-agent over WireGuard** (never public UDP to NAS).

---

## 1. Document control

| Version | Date | Changes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial LLD for critical modules 1–12 |

**Related:** Security design `docs/design/2026-08-03-syntropy-security-design.md`.

---

## 2. Repository & process layout

```
/
  apps/
    web/                          # Next.js (portal + admin + agent)
  services/
    api/                          # Go Web API + workers (one module path tree)
      cmd/
        api/main.go               # HTTPS REST (C-API)
        worker/main.go            # Outbox, sweepers, acctsync (C-WRK)
        hub-agent/main.go         # Optional colocated binary (or deploy/)
      internal/
        auth/
        kms/
        payments/
        webhooks/
        outbox/
        entitlements/
        radiuswriter/
        portal/                   # hotspot_login handoff + public portal handlers
        grace/
        coa/
        agents/
        fleet/
        httpapi/                  # Chi routes, middleware wiring
        domain/                   # shared types, errors, money
        store/                    # pgx repositories
      pkg/                        # optional small pure libs (safe to import externally)
  deploy/
    compose/
    radius/
    wireguard/
  docs/
```

**Process split (HLD freeze):**

| Process | Packages that run | Public traffic |
| :--- | :--- | :--- |
| `cmd/api` | auth, payments (HTTP), webhooks, portal, agents, fleet, kms client | Yes — `api.syntropy.io` |
| `cmd/worker` | outbox claim, radiuswriter, coa client, grace sweeper, acctsync, comms | No |
| Hub-agent | peers + CoA UDP egress | mTLS only from API network |

**Rule:** C-API **enqueues** outbox events only. C-WRK **claims** and executes `provision`, `upgrade`, `revoke`, `coa_disconnect`, comms.

---

## 3. Shared domain primitives

```go
// services/api/internal/domain/money.go
package domain

type Kobo int64 // NGN minor unit; never float

// services/api/internal/domain/ids.go
type OrgID uuid.UUID
type RouterID uuid.UUID
type IntentID uuid.UUID
type EntitlementID uuid.UUID
type AgentID uuid.UUID

// services/api/internal/domain/errors.go
var (
    ErrNotFound           = errors.New("not_found")
    ErrConflict           = errors.New("conflict")
    ErrForbidden          = errors.New("forbidden")
    ErrValidation         = errors.New("validation")
    ErrRateLimited        = errors.New("rate_limited")
    ErrInsufficientFunds  = errors.New("insufficient_wallet_balance")
    ErrIdempotencyMismatch = errors.New("idempotency_mismatch")
    ErrProvisionPending   = errors.New("provision_pending")
    ErrAlreadyRevealed    = errors.New("credentials_already_revealed")
)
```

**Error envelope (wire):** map domain errors → HTTP + `{ "error": { "code", "message", "details?" } }` in `httpapi`.

---

## 4. Module LLD index

| # | Module | Primary path | Phase |
| :--- | :--- | :--- | :--- |
| 1 | auth | `internal/auth` | 0 |
| 2 | kms/secrets | `internal/kms` | 0 |
| 3 | payments | `internal/payments` | 1 |
| 4 | webhooks | `internal/webhooks` | 1 |
| 5 | outbox | `internal/outbox` | 1 |
| 6 | entitlements + radiuswriter | `internal/entitlements`, `internal/radiuswriter` | 1 |
| 7 | hotspot_login handoff | `internal/portal` | 1 |
| 8 | grace sweeper | `internal/grace` | 2 |
| 9 | coa via hub-agent | `internal/coa` | 2 |
| 10 | agents wallet | `internal/agents` | 3 |
| 11 | fleet bootstrap | `internal/fleet` | 0.5 |
| 12 | Next.js app structure | `apps/web` | 0–1 |

---

# Module 1 — auth

## 1.1 Purpose

Issue and verify **member** and **agent** JWTs; enforce RBAC on every protected route; never trust client-supplied `org_id` without claim + ownership check.

**Hosts:** members/agents authenticate via `app.syntropy.io` → `api.syntropy.io`. Portal remains public + rate-limited (opaque `portal_session` optional later).

## 1.2 Package layout

```
services/api/internal/auth/
  jwt.go            # Issue / Parse / claims
  password.go       # bcrypt/argon2id hash verify
  middleware.go     # RequireMember, RequireAgent, RequireRole
  service.go        # Login, Refresh, Logout, AgentLogin
  store.go          # User/agent credential lookup interface
  types.go
  auth_test.go
```

## 1.3 Public interfaces

```go
package auth

type Role string // owner | admin | cashier | viewer

type MemberClaims struct {
    Sub   string `json:"sub"`    // user UUID
    OrgID string `json:"org_id"`
    Role  Role   `json:"role"`
    Typ   string `json:"typ"`    // "member"
    Exp   int64  `json:"exp"`
    Iat   int64  `json:"iat"`
    Jti   string `json:"jti"`
}

type AgentClaims struct {
    Sub     string `json:"sub"`      // agent UUID
    OrgID   string `json:"org_id"`
    AgentID string `json:"agent_id"`
    Typ     string `json:"typ"`      // "agent"
    Exp     int64  `json:"exp"`
    Iat     int64  `json:"iat"`
    Jti     string `json:"jti"`
}

type TokenPair struct {
    AccessToken  string
    RefreshToken string // optional Phase 1; opaque random if used
    ExpiresInSec int
}

type Service interface {
    LoginMember(ctx context.Context, email, password string) (TokenPair, MemberClaims, error)
    LoginAgent(ctx context.Context, orgHint, phone, pin string) (TokenPair, AgentClaims, error)
    Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
    Logout(ctx context.Context, jti string) error
    ParseAccess(token string) (any, error) // *MemberClaims | *AgentClaims
}

type Middleware interface {
    // Injects claims into context; 401 if missing/invalid.
    RequireMember(next http.Handler) http.Handler
    RequireAgent(next http.Handler) http.Handler
    // After RequireMember: 403 if role not in allowed.
    RequireRoles(roles ...Role) func(http.Handler) http.Handler
}

// Context helpers
func MemberFrom(ctx context.Context) (MemberClaims, bool)
func AgentFrom(ctx context.Context) (AgentClaims, bool)
```

## 1.4 Algorithms

### Member login

```
1. Normalize email (lower, trim)
2. Load user by email; if missing → 401 (same message as bad password)
3. Verify password hash (constant-time)
4. Load membership (org_id, role); if suspended → 403
5. Issue access JWT: HS256 or RS256 (prefer RS256 SaaS); TTL 15m default
6. Optional: store refresh token hash; TTL 7d
7. Audit: login_success (no password)
```

### Verify middleware

```
1. Authorization: Bearer <jwt>
2. Verify signature + exp + typ
3. Put claims on context
4. Downstream handlers MUST re-check resource.org_id == claims.org_id
```

### RBAC matrix (enforcement points)

| Role | Typical allow |
| :--- | :--- |
| owner | All org mutations incl. credentials, wallet top-up, delete |
| admin | CRUD sites/routers/packages/agents; no org transfer |
| cashier | Read packages/payments; issue vouchers if policy; no credential update |
| viewer | Read-only reports & lists |

Exact route map lives in `httpapi` route table; middleware only checks role set.

## 1.5 Concurrency

- Stateless JWT verification: safe concurrent.
- Refresh rotation: single-use refresh under `UPDATE … WHERE jti = $1 AND used_at IS NULL` (if refresh enabled).
- Login rate limit: redis/in-memory fixed window per IP (default 20/min) — HLD §9.1.4.

## 1.6 Failure handling

| Failure | Response |
| :--- | :--- |
| Bad credentials | 401 `INVALID_CREDENTIALS` |
| Expired JWT | 401 `TOKEN_EXPIRED` |
| Wrong role | 403 `FORBIDDEN` |
| Clock skew | Allow ±60s leeway on exp/iat |
| Signing key missing | Fail process start |

## 1.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: password hash | Correct verify; wrong password fails |
| Unit: JWT issue/parse | Claims round-trip; expired rejected |
| Unit: RequireRoles | owner OK on admin route; viewer 403 |
| Integration: login | Returns Bearer usable on `/v1/orgs/me` |
| Integration: cross-org | JWT org A cannot GET org B router (404) |
| Unit: agent typ | Agent JWT rejected by RequireMember |

---

# Module 2 — kms / secrets (envelope encrypt)

## 2.1 Purpose

Protect Paystack secret keys, org RADIUS secrets, RouterOS API passwords, and comms tokens at rest using **envelope encryption**. Database dumps must not yield usable plaintext secrets.

## 2.2 Package layout

```
services/api/internal/kms/
  envelope.go       # Encrypt / Decrypt
  provider.go       # KMSProvider interface
  local.go          # Self-host: AES-GCM master key from env
  cloud.go          # SaaS: AWS KMS / GCP KMS / Vault transit (adapter)
  zeroize.go
  envelope_test.go
```

## 2.3 Public interfaces

```go
package kms

type KeyID string

type EncryptedBlob struct {
    Ciphertext   []byte // AES-256-GCM(plaintext, DEK)
    DEKWrapped   []byte // Wrap(DEK) via CMK
    KMSKeyID     string
    KeyVersion   int
    Nonce        []byte // if not concatenated in ciphertext
}

type Provider interface {
    // WrapDEK encrypts a data encryption key with the customer master key.
    WrapDEK(ctx context.Context, keyID KeyID, dek []byte) (wrapped []byte, version int, err error)
    UnwrapDEK(ctx context.Context, keyID KeyID, wrapped []byte, version int) (dek []byte, err error)
}

type EnvelopeService interface {
    Encrypt(ctx context.Context, keyID KeyID, plaintext []byte) (EncryptedBlob, error)
    Decrypt(ctx context.Context, blob EncryptedBlob) (plaintext []byte, err error)
}
```

## 2.4 Algorithms

### Encrypt

```
1. Generate DEK = 32 random bytes (crypto/rand)
2. nonce = 12 random bytes
3. ciphertext = AES-256-GCM.Seal(nil, nonce, plaintext, aad)
   aad = org_id || purpose (e.g. "paystack_secret")
4. dek_wrapped, version = Provider.WrapDEK(cmk_id, dek)
5. Zeroize DEK and plaintext buffers in defer
6. Return EncryptedBlob
```

### Decrypt

```
1. dek = Provider.UnwrapDEK(...)
2. plaintext = AES-GCM.Open(...)
3. Zeroize dek after use
4. Caller zeroizes plaintext after use (Paystack HTTP client)
```

### Local provider (self-host)

- `SYNTROPY_MASTER_KEY` = 32-byte base64; wrap DEK with AES-GCM using master key + key version in header.
- Document rotation: dual-key decrypt period.

### Cloud provider

- Call KMS Encrypt/Decrypt or GenerateDataKey; store only wrapped material in PG.

## 2.5 Concurrency

- EnvelopeService is stateless after construction; safe concurrent.
- Cache unwrapped CMK handles if SDK supports; **never** cache tenant Paystack plaintext across requests longer than the call.

## 2.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| KMS unavailable | Return error → HTTP **503** on credential write/read paths needing decrypt |
| Corrupt ciphertext | Return `ErrDecryptFailed` → 500; log org_id only |
| Wrong key version | Try previous version if rotation window; else fail |

## 2.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: round-trip | Encrypt → Decrypt equals plaintext |
| Unit: tamper | Modified ciphertext fails Open |
| Unit: AAD mismatch | Decrypt with wrong AAD fails |
| Unit: zeroize | DEK not retained in struct after Encrypt returns |
| Integration: local provider | Env master key encrypts paystack secret row |

---

# Module 3 — payments

## 3.1 Purpose

Create **PaymentIntent** with immutable package snapshot; initialize Paystack transaction with **tenant secret** (server-side only); expose status for portal poll. Does **not** fulfill RADIUS (webhook + worker).

## 3.2 Package layout

```
services/api/internal/payments/
  service.go
  intent.go           # state machine helpers
  paystack_client.go  # Initialize, Verify
  snapshot.go
  store.go
  types.go
  service_test.go
```

## 3.3 Public interfaces

```go
package payments

type ChannelPref string // card | ussd | bank_transfer | any

type CreateIntentInput struct {
    PackageID          uuid.UUID
    RouterSlug         string
    ChannelPreference  ChannelPref
    Phone, Email       string
    MAC                net.HardwareAddr // optional
    ClientIP           net.IP
    IdempotencyKey     string // optional portal key
}

type CreateIntentResult struct {
    IntentID               uuid.UUID
    Status                 string
    AmountKobo             int64
    Currency               string // "NGN"
    PaystackReference      string
    PaystackPublic         *PaystackPublicParams // card/ussd
    BankTransfer           *BankTransferDetails  // VA path
    PaymentIntentExpiresAt time.Time
    GraceEligible          bool
    GraceMaxDurationSec    int
}

type PaystackPublicParams struct {
    PublicKey  string
    Email      string
    AmountKobo int64   // Next.js maps to Paystack Popup `amount`
    Reference  string
    Channels   []string
}

type BankTransferDetails struct {
    VAAccountNumber  string
    VABank           string
    VAAccountName    string
    VAExpiresAt      *time.Time
    DisplayAmountNaira string // "500.00" display only
}

type Service interface {
    CreateIntent(ctx context.Context, in CreateIntentInput) (CreateIntentResult, error)
    GetIntent(ctx context.Context, id uuid.UUID) (IntentView, error)
    // Admin support FR-PAY-09
    ManualVerify(ctx context.Context, orgID, intentID uuid.UUID) error
}

// Intent status enum (wire + DB)
const (
    StatusCreated                 = "created"
    StatusCheckoutOpened          = "checkout_opened"
    StatusAwaitingCustomerPayment = "awaiting_customer_payment"
    StatusGraceActive             = "grace_active"
    StatusPaid                    = "paid"
    StatusFulfillmentPending      = "fulfillment_pending"
    StatusFulfilled               = "fulfilled"
    StatusGraceExpired            = "grace_expired"
    StatusPaymentRejected         = "payment_rejected"
    StatusExpired                 = "expired"
    StatusRefunded                = "refunded"
    StatusDisputed                = "disputed"
)
```

## 3.4 Algorithms

### CreateIntent

```
1. Resolve router by slug → org_id, router_id (404 if unknown)
2. Rate-limit intent create (IP / MAC) per grace_policy / defaults
3. Load active package in same org; price_kobo >= 5000
4. package_snapshot = full JSON of package fields used for AAA (immutable)
5. amount_kobo = snapshot.price_kobo (never trust client amount)
6. clocks:
     payment_intent_expires_at = now + grace_policy.payment_intent_ttl_sec (3600)
7. paystack_reference = "jf_" + ulid/uuid compact unique
8. Decrypt tenant Paystack secret (kms)
9. POST Paystack /transaction/initialize:
     amount = amount_kobo, currency NGN, reference, email,
     channels per preference (bank_transfer isolated for CJ-2)
10. BEGIN
      INSERT payment_intents (status created|awaiting_customer_payment,
        package_snapshot, amount_kobo, VA fields if bank)
    COMMIT
11. Return public params only (never secret)
```

### State transitions (allowed)

```
created → checkout_opened | awaiting_customer_payment
awaiting_customer_payment → grace_active | paid | expired | payment_rejected
grace_active → paid | grace_expired | expired | payment_rejected
paid → fulfillment_pending → fulfilled
fulfilled → refunded | disputed  (via webhook/admin)
* unpaid terminals: grace_expired, expired, payment_rejected
```

Illegal transitions return `ErrConflict` (log + metric).

### Package snapshot shape (minimum)

```json
{
  "package_id": "uuid",
  "name": "1 Hour",
  "service_type": "hotspot",
  "price_kobo": 50000,
  "duration_sec": 3600,
  "data_bytes": null,
  "rate_limit": "2M/5M",
  "shared_users": 1
}
```

## 3.5 Concurrency

- Unique `paystack_reference` prevents double insert.
- Idempotency-Key on create: store hash of body; same key + same body → same intent; different body → 409.

## 3.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| Paystack initialize fail | No intent row (or row `created` + error for VA path per HLD); return 503/502 with code |
| Package inactive | 422 |
| Secret decrypt fail | 503 |
| Rate limit | 429 |

## 3.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: snapshot | Mid-flight package price change does not alter existing intent amount |
| Unit: state machine | Illegal paid→created rejected |
| Integration: create card | Mock Paystack; returns public_key + amount_kobo |
| Integration: bank VA | Persists va_account_number; grace.eligible true when policy on |
| Unit: kobo | Reject non-integer; min 5000 |

---

# Module 4 — webhooks

## 4.1 Purpose

Ingress Paystack events on `POST /v1/webhooks/paystack/{pathToken}`: **HMAC-SHA512** verify with tenant secret, **idempotent** payment insert, ACK ≤ 500ms p95, heavy work via outbox.

## 4.2 Package layout

```
services/api/internal/webhooks/
  paystack.go         # HTTP handler + verify
  events.go           # charge.success matrix
  signature.go
  store.go
  paystack_test.go
```

## 4.3 Public interfaces

```go
package webhooks

type PaystackHandler struct {
    Creds  CredentialLoader // pathToken → org + encrypted secret
    KMS    kms.EnvelopeService
    Store  PaymentStore
    Outbox outbox.Enqueuer
    Log    Logger
}

func (h *PaystackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request)

// Pure helpers
func VerifySignature(rawBody []byte, secret string, headerSig string) bool
// HMAC-SHA512 hex digest; subtle.ConstantTimeCompare
```

## 4.4 Algorithms

### Ingress (normative HLD §9.10.1)

```
1. pathToken = URL param
2. Load paystack_credentials by webhook_path_token; missing → 404
3. Read raw body (limit e.g. 1 MiB)
4. Decrypt secret; HMAC-SHA512(body, secret); compare to x-paystack-signature
   fail → 401 (no body detail)
5. Parse JSON event
6. Switch event (matrix):
   charge.success → handleSuccess (TX)
   charge.failed / reject → handleReject
   refund → handleRefund
   dispute → handleDispute
   else → 200 log ignore
7. On TX success → 200 empty
   On TX fail after valid sig → 500 (Paystack retries)
```

### handleSuccess TX

```
BEGIN
  amount_kobo, reference, transaction_id, paid_at, channel from event
  Load intent by paystack_reference FOR UPDATE
  IF intent.amount_kobo != event.amount → log mismatch; abort reject path (do not fulfill)
  INSERT payments (
    org_id, intent_id, paystack_reference, paystack_transaction_id,
    amount_kobo, channel, paid_at, raw_event
  ) ON CONFLICT (paystack_transaction_id) DO NOTHING
  IF NOT inserted:
    COMMIT; return 200  // pure idempotent replay
  UPDATE intent SET status='paid' THEN immediately 'fulfillment_pending'
    (or single write fulfillment_pending with paid_at)
  IF EXISTS entitlement for intent with status=grace OR pending grace:
    outbox.Enqueue(upgrade, entitlement_id, payload)
  ELSE:
    INSERT entitlement status=pending_fulfillment, source=payment,
      package_snapshot from intent, starts_at=now,
      expires_at=now+snapshot.duration_sec
    outbox.Enqueue(provision, entitlement_id, payload)
  Optional: outbox send_sms / send_whatsapp
COMMIT
```

### Signature

```go
mac := hmac.New(sha512.New, []byte(secret))
mac.Write(rawBody)
expected := hex.EncodeToString(mac.Sum(nil))
// constant-time compare expected vs header
```

## 4.5 Concurrency

- Unique on `paystack_transaction_id` and `paystack_reference` → at-least-once safe.
- Intent row `FOR UPDATE` serializes concurrent webhooks for same intent.
- Do **not** call Paystack or RADIUS inside webhook TX.

## 4.6 Failure handling

| Failure | HTTP | Notes |
| :--- | :--- | :--- |
| Bad path token | 404 | Avoid org enumeration via generic 404 |
| Bad HMAC | 401 | Metric `webhook_auth_fail` |
| Amount mismatch | 200 after reject path / alert | Never provision wrong amount |
| Deadlock | 500 | Retry by Paystack |
| Decrypt secret fail | 500 | Ops page |

**ACK-fast rule:** No SMS, no CoA, no external HTTP except already-loaded secret decrypt in-process.

## 4.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: HMAC | Valid sig passes; flipped bit fails; empty fails |
| Integration: success | Payment row + outbox provision; 200 |
| Integration: replay | Second POST no second payment / entitlement |
| Integration: amount mismatch | No provision |
| Load: ACK latency | Handler returns without worker sleep (mock store) |

---

# Module 5 — outbox

## 5.1 Purpose

Transactional enqueue of async side effects; multi-worker **claim** with `FOR UPDATE SKIP LOCKED`; exponential backoff; **dead-letter** after max attempts.

## 5.2 Package layout

```
services/api/internal/outbox/
  enqueue.go
  claim.go
  dispatcher.go
  types.go
  outbox_test.go
```

## 5.3 Public interfaces

```go
package outbox

type EventType string

const (
    EventProvision      EventType = "provision"
    EventUpgrade        EventType = "upgrade"
    EventRevoke         EventType = "revoke"
    EventCoADisconnect  EventType = "coa_disconnect"
    EventSendSMS        EventType = "send_sms"
    EventSendWhatsApp   EventType = "send_whatsapp"
    EventSendTelegram   EventType = "send_telegram"
)

type Status string // pending | processing | done | dead

type Message struct {
    ID            uuid.UUID
    OrgID         uuid.UUID
    AggregateType string
    AggregateID   uuid.UUID
    EventType     EventType
    Payload       json.RawMessage
    Status        Status
    Attempts      int
    NextAttemptAt time.Time
}

// Enqueuer used inside caller's DB transaction
type Enqueuer interface {
    EnqueueTx(ctx context.Context, tx pgx.Tx, msg NewMessage) error
}

type NewMessage struct {
    OrgID         uuid.UUID
    AggregateType string
    AggregateID   uuid.UUID
    EventType     EventType
    Payload       any
}

type Claimer interface {
    // Claim batch of due pending rows; mark processing.
    Claim(ctx context.Context, limit int) ([]Message, error)
    MarkDone(ctx context.Context, id uuid.UUID) error
    MarkRetry(ctx context.Context, id uuid.UUID, err error) error
    MarkDead(ctx context.Context, id uuid.UUID, err error) error
}

type Handler func(ctx context.Context, msg Message) error

type Dispatcher struct {
    Claimer  Claimer
    Handlers map[EventType]Handler
    // MaxAttempts default 12; base backoff 2s
}
func (d *Dispatcher) Run(ctx context.Context) error // loop poll
```

## 5.4 Algorithms

### Enqueue (same TX as money/intent change)

```
INSERT outbox (status=pending, attempts=0, next_attempt_at=now, ...)
```

### Claim

```
BEGIN
  SELECT * FROM outbox
  WHERE status='pending' AND next_attempt_at <= now()
  ORDER BY next_attempt_at
  FOR UPDATE SKIP LOCKED
  LIMIT $n
  UPDATE those SET status='processing', attempts=attempts+1
COMMIT
return rows
```

### Complete

```
on success → status=done
on error:
  if attempts >= max → status=dead; alert metric
  else status=pending; next_attempt_at = now + min(2^attempts, 3600)s + jitter
```

### Dispatcher loop

```
for {
  msgs = Claim(16)
  if empty { sleep 250ms–1s; continue }
  for msg in msgs {
    go or sequential Handle(msg)  // prefer sequential per process for DB pool; parallel N=4 workers
  }
}
```

## 5.5 Concurrency

- `SKIP LOCKED` allows multiple worker replicas without double-handle.
- Handlers **must be idempotent** (provision upsert; revoke if already revoked = OK).
- Processing stuck: sweeper re-queues `processing` older than 5m → pending (crash recovery).

## 5.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| Handler transient (FR down) | Retry with backoff |
| Handler permanent (bad payload) | Dead-letter + alert |
| DB unavailable | Loop backs off; metrics |

## 5.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: enqueue in TX | Rollback removes outbox row |
| Integration: claim | Two workers claim disjoint sets |
| Integration: retry | Fail once → pending with future next_attempt |
| Integration: dead | After max attempts status=dead |
| Unit: handler map | Unknown event → dead or retry policy explicit |

---

# Module 6 — entitlements + radiuswriter

## 6.1 Purpose

Materialize access rights: create entitlement rows; write FreeRADIUS `radcheck` / `radreply` (and session_bindings); compute **remaining Session-Timeout**; apply rate/byte limits; username `e_<uuid>`.

## 6.2 Package layout

```
services/api/internal/entitlements/
  service.go          # create skeleton, revoke domain, restore token
  bindings.go
  restore.go
  types.go

services/api/internal/radiuswriter/
  writer.go           # UpsertAuth, ClearAuth
  attrs.go            # Session-Timeout, Mikrotik-Rate-Limit, limits
  password.go         # generate PAP password
  writer_test.go
```

## 6.3 Public interfaces

```go
package entitlements

type Status string
const (
    StatusPendingFulfillment Status = "pending_fulfillment"
    StatusGrace              Status = "grace"
    StatusActive             Status = "active"
    StatusExpired            Status = "expired"
    StatusRevoked            Status = "revoked"
)

type Entitlement struct {
    ID               uuid.UUID
    OrgID            uuid.UUID
    RouterID         uuid.UUID
    ServiceType      string // hotspot | pppoe
    Source           string // payment | voucher | grace | admin | recharge
    SourceID         uuid.UUID
    PackageSnapshot  json.RawMessage
    StartsAt         time.Time
    ExpiresAt        time.Time
    BytesLimit       *int64
    BytesUsed        int64
    Status           Status
    Phone            *string
    CredentialsDeliveredAt *time.Time
    RestoreTokenHash []byte
}

type Service interface {
    CreateSkeleton(ctx context.Context, tx pgx.Tx, in CreateInput) (Entitlement, string /*plaintext pw only if needed*/, error)
    MarkActive(ctx context.Context, id uuid.UUID) error
    MarkGrace(ctx context.Context, id uuid.UUID) error
    Revoke(ctx context.Context, id uuid.UUID, reason string) error
}

package radiuswriter

type Attrs struct {
    Username          string // e_<uuid>
    Password          string // Cleartext-Password
    SessionTimeoutSec int
    RateLimit         string
    RecvLimit         *uint64
    XmitLimit         *uint64
    SimultaneousUse   int
    InterimInterval   int // 120
    // PPPoE extras
    FramedIP   *net.IP
    FramedPool *string
}

type Writer interface {
    // Idempotent upsert radcheck + radreply for username
    Upsert(ctx context.Context, attrs Attrs) error
    // Delete/disable rows so Access-Request rejects
    Revoke(ctx context.Context, username string) error
    // Upgrade mid-session attrs (same password unless rotate)
    UpdateReply(ctx context.Context, username string, reply ReplyOnly) error
}

func RadiusUsername(entitlementID uuid.UUID) string {
    return "e_" + strings.ToLower(entitlementID.String())
}

func RemainingSessionTimeout(expiresAt time.Time, now time.Time) int {
    sec := int(expiresAt.Sub(now).Seconds())
    if sec < 1 {
        return 1 // or 0 to force expire
    }
    return sec
}
```

## 6.4 Algorithms

### Provision handler (outbox `provision`)

```
1. Load entitlement + intent/router; status must be pending_fulfillment or grace path
2. Parse package_snapshot
3. username = e_<entitlement_id>
4. password = crypto random 16+ (alphabet [A-Za-z0-9]) — generate if not yet in radcheck
5. expires_at:
     grace → min(grace_access_until, now+policy)
     paid → starts_at + snapshot.duration_sec
6. session_timeout = RemainingSessionTimeout(expires_at, now)
7. Upsert radcheck:
     Cleartext-Password := password
     Simultaneous-Use := snapshot.shared_users
8. Upsert radreply:
     Session-Timeout := session_timeout
     Mikrotik-Rate-Limit := snapshot.rate_limit
     Mikrotik-Recv/Xmit-Limit from data_bytes if set
     Acct-Interim-Interval := 120
9. Upsert session_bindings (radius_username, nas_id, nas_identifier, wg_coa_target_ip from router)
10. Set entitlement status = grace | active
11. Set intent fulfilled if paid path
12. Password plaintext is NOT stored in app DB; only available to handoff via re-read radcheck Cleartext-Password once (or handoff service caches sealed until first reveal)
```

**Password storage note (HLD):** Prefer no app plaintext column; handoff reads `radcheck` Cleartext-Password under restricted role, then sets `credentials_delivered_at`. If security policy forbids app reading Cleartext-Password after write, store encrypted one-time token in app and delete after reveal — implementer choice; LLD default = **read radcheck until delivered**.

### Upgrade handler (grace → paid)

```
1. Update entitlement expires_at = paid_at/now + snapshot.duration_sec; status=active
2. UpdateReply full attrs; Session-Timeout remaining
3. Enqueue coa_disconnect? No — enqueue CoA update via coa module (packet_type=coa)
4. Intent → fulfilled
```

### Revoke

```
1. entitlement status=revoked
2. radiuswriter.Revoke(username)
3. outbox coa_disconnect
```

## 6.5 Concurrency

- Upsert by username unique; concurrent provision of same entitlement: one wins (idempotent).
- bytes_used updates from acctsync separate (optimistic).

## 6.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| RADIUS SQL write fail | outbox retry; entitlement stays pending_fulfillment |
| Expired before provision | Mark expired; no RADIUS write |
| late_fulfill_until passed | Dead-letter + support flag |

## 6.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: RadiusUsername | `e_` + lowercase uuid |
| Unit: RemainingSessionTimeout | floor seconds; never huge negative |
| Integration: Upsert | radcheck/radreply rows match attrs |
| Integration: provision idempotent | Two provision events → one user |
| Integration: revoke | Access-Request would reject (or rows gone) |
| Unit: grace timeout ≤ policy | Session-Timeout ≤ 300 default |

---

# Module 7 — hotspot_login handoff

## 7.1 Purpose

Once-only reveal of Hotspot PAP credentials for **paid, grace, voucher, restore, admin re-issue** via shared contract `GET /v1/portal/entitlements/{id}/hotspot_login`.

## 7.2 Package layout

```
services/api/internal/portal/
  packages.go
  intents.go
  grace.go
  redeem.go
  restore.go
  hotspot_login.go    # handoff
  rate_limit.go
  handlers_test.go
```

## 7.3 Public interfaces

```go
package portal

type HotspotLogin struct {
    Username    string `json:"username"`
    Password    string `json:"password,omitempty"`
    LoginURL    string `json:"login_url"`
    LoginMethod string `json:"login_method"` // "http_pap_form"
    Dst         string `json:"dst"`
}

type HotspotLoginResponse struct {
    HotspotLogin         *HotspotLogin `json:"hotspot_login"`
    HotspotLoginRevealed bool          `json:"hotspot_login_revealed"`
    EntitlementStatus    string        `json:"entitlement_status"`
}

type HandoffService interface {
    // RevealOnce: 200 with password iff grace|active, provisioned, credentials_delivered_at IS NULL
    RevealOnce(ctx context.Context, entitlementID uuid.UUID, clientMeta ClientMeta) (HotspotLoginResponse, error)
    // After admin regenerate or restore re-issue: clear delivered flag
    ClearDelivered(ctx context.Context, entitlementID uuid.UUID) error
}
```

## 7.4 Algorithms

```
RevealOnce(entitlement_id):
  1. Load entitlement + router (org via router)
  2. If not hotspot → 422
  3. If status not in (grace, active) → 404 or 409 PROVISION_PENDING if pending_fulfillment
  4. If pending_fulfillment or radcheck missing → 409 PROVISION_PENDING
  5. BEGIN
       SELECT credentials_delivered_at FOR UPDATE
       IF delivered_at IS NOT NULL:
         COMMIT
         return { username, login_url, login_method, dst, revealed: true } // no password
       password = read Cleartext-Password from radcheck
       UPDATE entitlements SET credentials_delivered_at = now()
     COMMIT
  6. return full hotspot_login with password
```

**Embed shortcut:** `GET /v1/portal/intents/{id}` may call same logic when status `grace_active` or `fulfilled` and bind known entitlement_id.

**login_url:** `routers.hotspot_login_base_url` (e.g. `http://10.10.0.1/login`).  
**dst:** `https://gate.syntropy.io/connected` (or portal path).

## 7.5 Concurrency

- `FOR UPDATE` on entitlement prevents double-reveal races.
- Two concurrent GETs: one gets password; other gets revealed=true.

## 7.6 Failure handling

| Condition | Code |
| :--- | :--- |
| Provision pending | 409 `PROVISION_PENDING` |
| Already revealed | 200 without password |
| Revoked/expired | 404 |
| Wrong service type | 422 |

Portal UX: poll with backoff; on login POST fail show manual copy fields once password known client-side (sessionStorage short-lived).

## 7.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Integration: first reveal | password present; delivered_at set |
| Integration: second reveal | password omitted; revealed true |
| Integration: pending | 409 |
| Unit: grace+paid+voucher | same response shape |
| Integration: regenerate | clears delivered; password new |

---

# Module 8 — grace sweeper

## 8.1 Purpose

Enforce the **three clocks**: grace access window, payment intent expiry, late fulfill window. Expire grace, revoke unpaid access, expire intents, flag stuck fulfills.

## 8.2 Package layout

```
services/api/internal/grace/
  sweeper.go
  policy.go
  sweeper_test.go
```

## 8.3 Public interfaces

```go
package grace

type Policy struct {
    Enabled                 bool
    MaxDurationSec          int // 300
    GraceGrantsPerMACHour   int
    GraceGrantsPerIPHour    int
    GraceGrantsPerPhoneDay  int
    PaymentIntentTTLSec     int // 3600
    LateFulfillDays         int // 7
}

type Sweeper struct {
    Store  Store
    Outbox outbox.Enqueuer
    Now    func() time.Time
    Batch  int
}

func (s *Sweeper) RunOnce(ctx context.Context) error
func (s *Sweeper) RunLoop(ctx context.Context, every time.Duration) error
```

## 8.4 Algorithms

### Clock definitions

| Clock | Field | Default |
| :--- | :--- | :--- |
| Grace | `grace_access_until` | now+5m at grant |
| Intent expiry | `payment_intent_expires_at` | now+1h at create |
| Late fulfill | `paid_at + late_fulfill_days` | 7d after paid |

### RunOnce

```
// A. Grace ended unpaid
SELECT intents WHERE status=grace_active AND grace_access_until < now()
FOR each:
  BEGIN
    UPDATE intent → grace_expired (if still unpaid)
    Load grace entitlement → outbox revoke + coa_disconnect
  COMMIT

// B. Intent TTL unpaid
SELECT intents WHERE status IN (created, awaiting..., grace_expired)
  AND payment_intent_expires_at < now() AND not paid
  → status=expired; revoke any residual grace entitlement

// C. Stuck fulfillment
SELECT intents WHERE status=fulfillment_pending
  AND paid_at + late_fulfill_days < now()
  → metric + optional dead-letter open provision; do not auto-refund
```

### Grace grant (API path, not sweeper)

```
POST /v1/portal/intents/{id}/grace
1. Intent must exist, unpaid, bank path eligible, policy enabled
2. Rate limits MAC/IP/phone
3. grace_consumed false → set true
4. grace_access_until = now + max_duration_sec
5. Create entitlement pending_fulfillment source=grace
6. intent → grace_active
7. outbox provision (short Session-Timeout)
```

## 8.5 Concurrency

- Sweeper single-flight per row via `FOR UPDATE SKIP LOCKED`.
- Multiple replicas OK with skip locked.

## 8.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| Revoke outbox fail | Retry next sweep (status still grace_active until transition succeeds) |
| Clock skew | Use DB `now()` in SQL predicates |

## 8.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: policy defaults | 300 / 3600 / 7d |
| Integration: grace expire | Unpaid → grace_expired + revoke outbox |
| Integration: paid during grace | Sweeper does not revoke |
| Integration: intent expire | → expired |
| Unit: rate limit counters | 4th grace same MAC/hour denied |

---

# Module 9 — coa via hub-agent

## 9.1 Purpose

Worker-side CoA/DM: build attributes from `session_bindings`, call hub-agent `POST /internal/v1/coa` over **mTLS**, hub sends RADIUS CoA/DM to NAS `wg_allowed_ip:1700`.

**Never** invoke CoA on C-API request path.

## 9.2 Package layout

```
services/api/internal/coa/
  client.go           # hub-agent HTTP client
  builder.go          # attributes from bindings
  handler.go          # outbox handlers upgrade / coa_disconnect
  client_test.go
```

## 9.3 Public interfaces

```go
package coa

type PacketType string // coa | disconnect

type Request struct {
    TargetIP   string
    TargetPort int // 1700
    Secret     string // NAS/org RADIUS secret (memory only)
    PacketType PacketType
    Attributes map[string]string
}

type Response struct {
    OK   bool
    Code string // ack | nak | timeout
    Raw  string
}

type Client interface {
    Send(ctx context.Context, req Request) (Response, error)
}

type Service struct {
    Client Client
    Store  BindingStore
    KMS    kms.EnvelopeService
}

func (s *Service) CoAUpgrade(ctx context.Context, entitlementID uuid.UUID, reply radiuswriter.ReplyOnly) error
func (s *Service) Disconnect(ctx context.Context, entitlementID uuid.UUID) error
```

## 9.4 Algorithms

### CoAUpgrade (after radreply updated)

```
1. Load session_bindings + router wg_allowed_ip
2. Decrypt org/router RADIUS secret
3. attrs:
     User-Name = radius_username
     Session-Timeout = remaining
     Mikrotik-Rate-Limit = ...
     if acct_session_id != "" → Acct-Session-Id
     if mac → Calling-Station-Id
     NAS-Identifier if available
4. Client.Send(packet_type=coa, target_ip=wg_coa_target_ip)
5. Zeroize secret
6. If timeout/nak → return error for outbox retry
```

### Disconnect

```
Same identity attrs; packet_type=disconnect; no new limits
```

### Hub-agent (reference)

```
Listen mTLS only
UDP send to target:1700 with RFC 5176 attributes
3s timeout
Do not log secret or full password attrs
```

## 9.5 Concurrency

- One CoA per entitlement at a time (handler serial per aggregate optional).
- Outbox retries safe if session already updated.

## 9.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| WG down / timeout | Retry outbox; SQL already correct → re-auth eventually works |
| NAK | Metric + retry; after max dead + Telegram alert |
| Missing acct_session_id | Still send User-Name + MAC (degraded) |

## 9.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: builder | Prefer Acct-Session-Id when set |
| Integration: mock hub | Upgrade sends coa; disconnect sends disconnect |
| Unit: secret not logged | Logger scrubber test |
| Integration: outbox upgrade | radreply then CoA call order |

---

# Module 10 — agents wallet

## 10.1 Purpose

Atomic prepaid wallet debit for voucher batch issue; append-only **wallet_ledger**; balance never negative (`CHECK` + single-query update).

## 10.2 Package layout

```
services/api/internal/agents/
  service.go
  wallet.go
  vouchers.go
  print_payload.go
  store.go
  wallet_test.go
```

## 10.3 Public interfaces

```go
package agents

type WalletService interface {
    TopUp(ctx context.Context, orgID, agentID uuid.UUID, amountKobo int64, idemKey string, actor UserID) error
    // DebitAtomic: balance check + ledger in one TX
    DebitAtomic(ctx context.Context, orgID, agentID uuid.UUID, amountKobo int64, entryType string, idemKey string, meta any) (balanceAfter int64, err error)
}

type VoucherService interface {
    IssueBatch(ctx context.Context, agent AgentClaims, in BatchInput) (BatchResult, error)
    // codes plaintext returned once; store code_hash only
}

type BatchInput struct {
    PackageID      uuid.UUID
    Quantity       int
    IdempotencyKey string
}
```

## 10.4 Algorithms

### DebitAtomic

```
BEGIN
  -- Idempotency
  IF exists wallet_ledger (org_id, idempotency_key):
    return stored balance_after (same body only)
  UPDATE agents
    SET wallet_balance_kobo = wallet_balance_kobo - $amount
    WHERE id=$agent AND org_id=$org AND wallet_balance_kobo >= $amount
    RETURNING wallet_balance_kobo
  IF no row → ROLLBACK; ErrInsufficientFunds
  INSERT wallet_ledger (
    entry_type, amount_kobo = -$amount or positive with type voucher_issue,
    balance_after_kobo, idempotency_key, metadata
  )
COMMIT
```

**Convention:** `amount_kobo` in ledger is signed (negative debit) **or** positive with `entry_type` discriminating — pick one and freeze: **recommended signed amount** with `balance_after_kobo` always absolute.

### IssueBatch

```
1. Load package snapshot; total = price_kobo * qty
2. DebitAtomic(total, entry_type=voucher_issue, idemKey)
3. For i in qty:
     code = high entropy (e.g. 12 chars Crockford)
     INSERT vouchers (code_hash=SHA256(code||pepper), code_hint=last4, package_snapshot, ...)
4. Return codes + print payload once
```

### TopUp (owner/admin)

```
UPDATE balance += amount; INSERT ledger entry_type=topup; audit log
```

## 10.5 Concurrency

- Row lock on `agents` via `UPDATE … RETURNING` prevents overdraft under parallel debits.
- Unique `(org_id, idempotency_key)` prevents double debit.

## 10.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| Insufficient funds | 422 `INSUFFICIENT_WALLET_BALANCE` + details |
| Idempotency mismatch | 409 |
| Partial batch fail | Entire TX rollback (no partial vouchers without debit) |

## 10.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit/integration: concurrent debit | N parallel debits never negative; sum correct |
| Integration: idempotent debit | Same key → one ledger row |
| Integration: issue batch | balance decreases by price*qty |
| Unit: voucher hash | plaintext not stored; redeem finds hash |

---

# Module 11 — fleet bootstrap

## 11.1 Purpose

Router onboard: generate MikroTik `.rsc`, WireGuard peer desired state on hub-agent, **nas dual-store** (app ciphertext + FreeRADIUS operational secret), one-time secret reveal.

## 11.2 Package layout

```
services/api/internal/fleet/
  sites.go
  routers.go
  bootstrap.go
  rsc_template.go
  nas_store.go
  wg_client.go      # IF-API-WG peers
  bootstrap_test.go
```

## 11.3 Public interfaces

```go
package fleet

type BootstrapResult struct {
    RSC string `json:"rsc"`
    SecretsOneTime struct {
        WGPrivateKey string `json:"wg_private_key"`
        RadiusSecret string `json:"radius_secret"`
        APIUser      string `json:"api_user"`
        APIPassword  string `json:"api_password"`
    } `json:"secrets_one_time"`
    Public struct {
        WGPublicKey         string `json:"wg_public_key"`
        WGAddress           string `json:"wg_address"`
        NasIdentifier       string `json:"nas_identifier"`
        RadiusPrimary       string `json:"radius_primary"`
        RadiusAcct          string `json:"radius_acct"`
        HotspotLoginBaseURL string `json:"hotspot_login_base_url"`
    } `json:"public"`
}

type BootstrapService interface {
    Bootstrap(ctx context.Context, orgID, routerID uuid.UUID, actor MemberClaims) (BootstrapResult, error)
    // Re-bootstrap rotates secrets; sets bootstrap_secrets_delivered_at
}
```

## 11.4 Algorithms

### Create router

```
1. nas_identifier = "nf-" + first 12 hex of router UUID (unique)
2. Allocate wg_allowed_ip from pool (e.g. 10.66.0.0/16)
3. Ensure org RADIUS packet secret exists (generate 32+ bytes; kms encrypt) — org-scoped CGNAT freeze
4. Store router row; enforcement_mode default radius
```

### Bootstrap

```
1. Generate WG keypair; store public on router; private only in response once
2. PUT hub-agent /internal/v1/peers { public_key, allowed_ips: [wg_ip/32] }
3. Decrypt org RADIUS secret for .rsc emission
4. Dual-store FR:
     Materialize operational secret for FreeRADIUS catch-all / nas inventory
     (plaintext nas.secret or clients.conf managed — restricted role)
5. Optional: generate API user/pass for socket mode; encrypt pass in app
6. Render .rsc:
     - /interface wireguard + peer hub endpoint:51820 PersistentKeepalive=25
     - /radius add address=radius.syntropy.io secret=... comment=syntropy; /system identity set name=nas_identifier
     - /radius incoming enable; accept hub WG IP
     - hotspot profile RADIUS; walled-garden (gate/api/paystack/PSPs — not OS captive probes)
     - hotspot login.html (HTTP splash, WISPr, no-JS Continue) → Gate
     - hotspot connect.html same-origin PAP POST after voucher/payment
     - firewall: block public 8728; allow WG
7. Set bootstrap_secrets_delivered_at; return JSON
8. Never re-return private key; re-bootstrap rotates
```

### Walled garden domains (must include)

Pre-auth allowlist is Gate + API + PSPs only. OS captive-probe hosts
(`captive.apple.com`, `connectivitycheck.gstatic.com`,
`www.msftconnecttest.com`, …) must **not** be walled-garden — allowing them
makes the phone think it already has internet, so the splash never opens.

```
gate.syntropy.io
api.syntropy.io
paystack.com / *.paystack.com / *.paystack.co
checkout.paystack.com, api.paystack.co, js.paystack.co
*.interswitchng.com, *.flutterwave.com, *.remita.net
```

## 11.5 Concurrency

- IP pool allocation: transaction with unique constraint on `wg_allowed_ip`.
- Bootstrap concurrent: lock router row.

## 11.6 Failure handling

| Failure | Behavior |
| :--- | :--- |
| Hub-agent down | 503; no partial “delivered” flag |
| IP pool exhausted | 507/422 ops |
| Re-bootstrap without rotate confirm | Require query `?rotate=true` |

## 11.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: nas_identifier format | `nf-` + 12 hex |
| Unit: rsc contains | RADIUS nas-id, WG keepalive 25, walled garden hosts |
| Integration: dual-store | App ciphertext exists; FR secret materialize called |
| Integration: one-time | Second GET secrets empty / re-bootstrap required |
| Unit: peer payload | allowed_ips /32 only |

---

# Module 12 — Next.js app structure

## 12.1 Purpose

Single Next.js app for captive portal + admin + agent; **no secrets**; consumes Go API only (`api.syntropy.io`).

## 12.2 Package layout

```
apps/web/
  app/
    (portal)/                 # route group — gate.syntropy.io
      layout.tsx              # minimal chrome, mobile-first
      page.tsx                # optional marketing
      r/[token]/page.tsx      # restore deep link
      p/[routerSlug]/
        page.tsx              # package list
        checkout/page.tsx
        status/[intentId]/page.tsx
        connected/page.tsx
    (app)/                    # route group — app.syntropy.io
      layout.tsx
      login/page.tsx
      dashboard/page.tsx
      sites/...
      routers/...
      packages/...
      payments/...
      agents/...
      settings/paystack/page.tsx
      settings/comms/page.tsx
    layout.tsx
    globals.css
  src/
    lib/
      api-client.ts           # fetch wrapper → API_BASE
      auth.ts                 # access token memory; agent vs member
      paystack-popup.ts       # public key only; amount = amount_kobo
      hotspot-login.ts        # POST credentials to NAS login_url
      types.ts
    components/
      portal/
      admin/
      agent/
  middleware.ts               # host-based route hints only (not security boundary)
  package.json
```

**Env (public only):**

```
NEXT_PUBLIC_API_BASE_URL=https://api.syntropy.io
NEXT_PUBLIC_PORTAL_HOST=gate.syntropy.io
NEXT_PUBLIC_APP_HOST=app.syntropy.io
```

**Forbidden in Next.js:** Paystack secret, RADIUS secrets, DB URLs with write creds, KMS keys, hub-agent mTLS certs.

## 12.3 API client

```ts
// src/lib/api-client.ts
export async function api<T>(
  path: string,
  opts: RequestInit & { idempotencyKey?: string; token?: string } = {}
): Promise<T> {
  const headers = new Headers(opts.headers);
  headers.set("Content-Type", "application/json");
  if (opts.token) headers.set("Authorization", `Bearer ${opts.token}`);
  if (opts.idempotencyKey) headers.set("Idempotency-Key", opts.idempotencyKey);
  const res = await fetch(`${process.env.NEXT_PUBLIC_API_BASE_URL}${path}`, {
    ...opts,
    headers,
  });
  // map error envelope; no silent swallow of 401
}
```

## 12.4 Portal payment → login flow (client)

```
1. GET /v1/portal/{slug}/packages
2. POST /v1/portal/intents → paystack public params OR bank VA
3. Card: Paystack Popup with amount = amount_kobo, public_key, reference
4. Poll GET /v1/portal/intents/{id} until fulfilled | grace_active | terminal
5. Resolve entitlement_id
6. GET /v1/portal/entitlements/{id}/hotspot_login
7. hotspot-login.ts: form POST to login_url (username, password, dst)
8. Show Connected + restore instructions
```

## 12.5 Concurrency / UX

- Poll backoff: 1s → 2s → 3s cap 3s; stop on terminal.
- Token in memory (sessionStorage optional); not localStorage for long-lived admin if XSS risk high — Phase 1 HLD allows memory/sessionStorage.
- CORS: API allows wifi + app origins only.

## 12.6 Failure handling

| Failure | UX |
| :--- | :--- |
| API 429 | “Too many tries; wait” |
| PROVISION_PENDING | Keep spinner |
| Login POST fail | Show manual user/pass + copy |
| Already revealed | Restore / contact attendant |

## 12.7 Tests required

| Test | Asserts |
| :--- | :--- |
| Unit: api-client | Sends Idempotency-Key; maps error.code |
| Unit: paystack mapping | amount field is kobo integer |
| Unit: hotspot-login | Builds form fields username/password/dst |
| E2E staging | CJ-1 happy path against mock API |
| Static: no secret | CI grep forbids `sk_live`, `sk_test` in apps/web |

---

# 13. End-to-end sequences (normative pseudocode)

## 13.1 Payment → provision (CJ-1 card/USSD)

```
Actor: Chidi Browser, Next.js, Go API, Paystack, PG, Worker, FreeRADIUS, MikroTik

1. Browser → NAS associate SSID
2. NAS redirect → https://gate.syntropy.io/p/{slug}?mac=&ip=
3. Next.js → GET /v1/portal/{slug}/packages
4. Next.js → POST /v1/portal/intents { package_id, router_slug, channel_preference, mac, ... }
5. API:
     resolve router/org
     snapshot package
     insert payment_intents (amount_kobo, reference, expires_at)
     decrypt Paystack secret
     Paystack Transaction Initialize
     return { paystack: { public_key, amount_kobo, reference, channels } }
6. Next.js opens Paystack Popup (amount = amount_kobo)
7. Paystack → POST /v1/webhooks/paystack/{pathToken}
     HMAC-SHA512 verify
     BEGIN
       INSERT payment ON CONFLICT DO NOTHING
       if inserted:
         intent → fulfillment_pending
         INSERT entitlement pending_fulfillment
         INSERT outbox provision
     COMMIT
     200 ACK
8. Worker claims outbox provision:
     password = random
     UPSERT radcheck User-Name=e_<uuid> Cleartext-Password
     UPSERT radreply Session-Timeout=remaining, Mikrotik-Rate-Limit, Interim=120
     session_bindings
     entitlement → active
     intent → fulfilled
9. Next.js poll intent → fulfilled + entitlement_id
10. Next.js → GET /v1/portal/entitlements/{id}/hotspot_login  // once
11. Next.js → POST http://{gateway}/login username password dst
12. NAS → FreeRADIUS Access-Request
13. FreeRADIUS → Access-Accept + attrs
14. User online; optional outbox send_sms
```

```mermaid
sequenceDiagram
  participant U as Browser
  participant WEB as Next.js
  participant API as Go API
  participant PS as Paystack
  participant PG as PostgreSQL
  participant WRK as Worker
  participant FR as FreeRADIUS
  participant NAS as MikroTik

  U->>WEB: Select package
  WEB->>API: POST /v1/portal/intents
  API->>PG: INSERT intent + snapshot
  API->>PS: initialize
  API-->>WEB: public checkout params
  U->>PS: Pay
  PS->>API: charge.success
  API->>PG: payment + entitlement skeleton + outbox
  API-->>PS: 200
  WRK->>PG: radcheck/radreply; active; fulfilled
  WEB->>API: poll intent
  WEB->>API: GET hotspot_login once
  WEB->>NAS: POST /login
  NAS->>FR: Access-Request
  FR-->>NAS: Access-Accept
```

## 13.2 Grace grant → upgrade (CJ-2 bank transfer)

```
1. POST /v1/portal/intents channel_preference=bank_transfer
   → VA details; grace.eligible=true; payment_intent_expires_at=+1h
2. POST /v1/portal/intents/{id}/grace
   rate-limit check
   grace_access_until = now+5m
   entitlement pending_fulfillment source=grace
   intent → grace_active
   outbox provision
3. Worker provision:
   Session-Timeout ≤ remaining grace
   entitlement status=grace
4. GET hotspot_login once → NAS login → online (limited time)
5a. Webhook charge.success during grace:
      payment insert
      outbox upgrade (not new entitlement)
      Worker: expires_at = now+package.duration; radreply full; status=active
      Worker: CoA via hub-agent (new Session-Timeout/rate)
      intent → fulfilled
5b. Grace sweeper: grace_access_until < now and unpaid:
      intent → grace_expired
      outbox revoke + coa_disconnect
      (intent may remain open until payment_intent_expires_at)
5c. Paid after grace_expired but before intent expiry / late window:
      outbox provision full paid entitlement (new or revive per policy: prefer new bind)
      portal hotspot_login again if needed
```

```mermaid
sequenceDiagram
  participant WEB as Next.js
  participant API as Go API
  participant WRK as Worker
  participant HUB as Hub-agent
  participant NAS as MikroTik
  participant PS as Paystack

  WEB->>API: POST intents bank_transfer
  WEB->>API: POST grace
  WRK->>WRK: provision short timeout
  WEB->>NAS: login (grace)
  alt Paid during grace
    PS->>API: charge.success
    WRK->>WRK: upgrade radreply
    WRK->>HUB: CoA
    HUB->>NAS: CoA-Request
  else Grace ends unpaid
    WRK->>WRK: revoke
    WRK->>HUB: Disconnect
  end
```

---

# 14. Cross-module dependency graph

```
auth ─────────────► httpapi (all protected routes)
kms  ─────────────► credentials, payments, webhooks, fleet, coa, comms
payments ─────────► kms, store, (paystack HTTP)
webhooks ─────────► kms, payments store, entitlements skeleton, outbox
outbox ───────────► radiuswriter, coa, comms (worker)
entitlements ─────► store
radiuswriter ─────► FR SQL
portal handoff ───► entitlements, radiuswriter read, fleet login_url
grace ────────────► outbox revoke
coa ──────────────► hub-agent, kms, session_bindings
agents ───────────► store ledger, vouchers → portal redeem → entitlements
fleet ────────────► kms, hub-agent, nas dual-store, rsc
Next.js ──────────► IF-WEB-API only
```

---

# 15. Test strategy summary

| Layer | Tools | Critical coverage |
| :--- | :--- | :--- |
| Unit | `go test` | JWT, HMAC, envelope, kobo math, Session-Timeout, state machine, wallet debit |
| Integration | testcontainers PG + FR SQL schema | Webhook idempotency, outbox claim, provision upsert, handoff once-only |
| Contract | httptest | OpenAPI portal + webhook paths |
| E2E lab | MikroTik + Paystack test | CJ-1, CJ-2 grace upgrade CoA |
| Frontend | vitest / playwright | API client, no secrets, login form POST |
| Load | k6 | Webhook ACK p95 ≤ 500ms; concurrent wallet debits |

**PRD traceability:** each module section maps to FR-AUTH, FR-PAY, FR-ENT, FR-AGT, FR-FLT, NFR-SEC, NFR-REL as listed in HLD §20.

---

# 16. Implementation order (align HLD PR plan)

| Order | Modules | HLD PRs |
| :--- | :--- | :--- |
| 1 | kms, auth | PR-03, PR-04 |
| 2 | fleet bootstrap | PR-06, PR-07 |
| 3 | payments + webhooks + outbox | PR-10, PR-11 |
| 4 | entitlements + radiuswriter + handoff | PR-12, PR-13 |
| 5 | grace + coa | PR-15, PR-16 |
| 6 | agents wallet | PR-24 |
| 7 | Next.js portal/app shells | PR-01, PR-13 continuous |

---

# 17. Open implementer choices (defaults)

| Topic | Default freeze |
| :--- | :--- |
| JWT alg | RS256 SaaS; HS256 acceptable single-tenant self-host |
| Password hash | argon2id |
| Outbox poll | 250ms idle; batch 16; max attempts 12 |
| Handoff password source | radcheck Cleartext-Password until delivered |
| Wallet ledger sign | signed `amount_kobo` |
| Portal token | none Phase 1; entitlement id + rate limits |

---

## Document history

| Version | Date | Notes |
| :--- | :--- | :--- |
| 1.0.0 | 2026-08-03 | Initial critical-modules LLD for Syntropy |

---

*End of LLD Critical Modules v1.0.0 — Syntropy*
