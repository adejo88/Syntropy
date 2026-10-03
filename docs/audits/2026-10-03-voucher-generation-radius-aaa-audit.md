# Voucher generation → RADIUS AAA audit

| Field | Value |
| :--- | :--- |
| **Date** | 2026-10-03 |
| **Scope** | Admin voucher/package generation → redeem → provisioning → FreeRADIUS 3.2.8 enforcement |
| **Method** | Live testing against the dev stack (api :8088, web :3001, `syntropy-dev-postgres`, `syntropy-dev-radius`) + reading the shipped radius image, not static reasoning |
| **Status** | **Remediation in progress.** §4 decisions are approved and implementation is running on this branch. **Fixed and verified live: AAA-01, AAA-02, AAA-03 (D3, now ADR 0012), AAA-04 in both halves (throttling + D4 keyed hash), AAA-05, AAA-06** — see the "Fixed" note in each item. **Open: AAA-07 (its per-org-lookup half is done as part of D4; the expired-unused sweep is not), AAA-08.** |
| **Research pass 2** | The §4 open questions have since been answered from primary sources (NIST SP 800-63B, MikroTik official docs, FreeRADIUS docs/shipped config). Findings AAA-02/04/05 were **corrected** accordingly — see the "NIST" and "protocol" notes inside each item. |
| **Research pass 3** | While implementing AAA-05/06 I measured the alphabets the code actually ships instead of trusting the "Crockford" label. That invalidated pass 2's arithmetic: the default set is **32 symbols (5.00 bits/char)**, not 31, so 4 chars = 20.0 bits, 13 chars = 65 bits, and the modulo bias in AAA-06 never applied to the default charset at all. Pass 2 also missed a real defect it was close to: `charset: "digits"` at the 6-char batch minimum was **19.9 bits**, under the floor. AAA-05 and AAA-06 carry the corrected numbers. |

---

## 1. What was proven, not assumed

### 1.1 The voucher lifecycle works end-to-end

Redeemed a special code and a multi-use code and read the rows the pipeline actually wrote.

`POST /v1/portal/redeem` → `entitlements` (`radius_username = e_<uuid>`, source `voucher`) → outbox `provision` → `radcheck` + `radreply`.

| `radcheck` (checks) | `radreply` (replies) |
| :--- | :--- |
| `Cleartext-Password := <code>` | `Session-Timeout` (capped to remaining life) |
| `Simultaneous-Use := 1` | `Idle-Timeout 1800` |
| `Expiration := Oct 03 2026 12:09:18` | `Acct-Interim-Interval 60` |
| `NAS-Identifier == syn-devtest-01` | `Mikrotik-Rate-Limit 10M/10M` |
| | `WISPr-Bandwidth-Max-Down/Up 10000000` |
| | `Port-Limit 1`, `Mikrotik-Group syntropy-1dev` |

### 1.1b Live RADIUS enforcement (radclient against the running `syntropy-dev-radius`)

Three synthetic users were inserted, authenticated for real, then deleted.

| Test | Result | Meaning |
| :--- | :--- | :--- |
| Valid user, matching NAS | **Access-Accept**, `Session-Timeout = 7140` | The `radreply_auth` view recomputes remaining life live (stored row said 7200) |
| Same user, `Expiration` in the past | **Access-Reject** | The Go `Mon DD YYYY HH:MM:SS` format in `BuildExpirationCheck` (`radiuswriter/attrs.go:190`) parses correctly, and `:=` in `radcheck` **is** enforced — no operator bug |
| Valid password, `NAS-Identifier` pinned to another NAS | **Access-Reject** | The cross-NAS password-reuse defence genuinely works |

### 1.2 Money/integrity controls that held under test

- **Race-safe single use.** 6 concurrent redemptions of one fresh code → exactly **1** entitlement, `redemptions_used = 1`. `FOR UPDATE` on the `code_hash` row (`agents/service.go:575`).
- **Multi-use cap.** A 2-redemption voucher issued a second entitlement to a different MAC, then refused a third.
- **Cross-org isolation.** A voucher from org `6ef93376…` redeemed on router `main` (org `d5492fc2…`) → `AUTH_FORBIDDEN`. The dev failure I hit early on was this guard working, not a bug.
- **Code secrecy.** Full codes never appear in the admin DOM after print; KMS ciphertext is nulled on final redemption (`has_ct = f` observed). `GetVoucher` never returns the full code.
- **Least privilege.** `syntropy_radius` holds SELECT only on auth tables, INSERT/UPDATE only on `radacct`/`radpostauth`/`nasreload`, and no DELETE anywhere (migration 000024).
- **Fail-loud boot.** The container refuses to start unless `sql` + `expiration` are wired into `authorize{}` and `session{ sql }` exists for `Simultaneous-Use` (`deploy/radius/docker-entrypoint.sh:150-185`).

---

## 2. Findings

### AAA-01 — CRITICAL / outage: `syntropy_radius` cannot read `radreply_auth`, so every login is rejected

**Reproduced live.** Before any fix, all three radclient tests returned Access-Reject and the container logged:

```
rlm_sql_postgresql: 42501: INSUFFICIENT PRIVILEGE
ERROR: (0) sql: ERROR: rlm_sql_postgresql: ERROR:  permission denied for view radreply_auth
```

Migration `000033_quota_timeout_renew.up.sql:44` creates the view and `:78` grants SELECT to `syntropy_app` **only**. Migration `000024` (the radius grant job) predates the view and lists `radcheck, radreply, radgroupcheck, radgroupreply, radusergroup, nas` — `radreply_auth` is absent. The `sql` module's `authorize_reply_query` is pointed at that view (`deploy/radius/raddb/mods-available/sql:21`, `patch-sql-queries.sh:42-50`), so the failure is in the authorize path and FreeRADIUS converts it to Access-Reject. **Result: total AAA outage — every paying user bounced back to the portal.**

Confirmed in the dev DB that the role has no grant on the view; granting `SELECT ON radreply_auth TO syntropy_radius` immediately turned all three tests green.

Note the guard in `docker-entrypoint.sh` only checks that `sql` is *named* in `authorize{}`; it cannot detect a permission error at runtime, which is why this fails silently at config time and loudly at the counter.

**Open question before fixing:** the dev grant I applied is not persistent or reproducible in production. Options are (a) a new migration granting by role prefix like 000024 already does, (b) extending the 000033 grant, or (c) teaching the radius healthcheck to run a real authorize query so this class of bug fails fast. This needs a decision, not just a patch.

> **Fixed 2026-10-03 (D1 = a + c).** `services/api/migrations/000035_aaa_radius_reply_auth_grant.up.sql` re-grants the whole radius read set by role prefix, idempotently, so both a repaired and a fresh install land in the same state. `deploy/radius/aaa-grant-probe.sh` runs a `SELECT 1 … WHERE false` against all seven authorize-path relations as the radius role and fails with the relation named, the fix pointed at, and no credentials echoed; `healthcheck.sh` gates readiness on it (300 s cache so the 15 s tick does not hammer Postgres), which meant the radius image needed `postgresql-client` and the compose healthcheck timeout went 5 s → 8 s. Verified live: revoking the grant reproduced `permission denied for view radreply_auth` (exit 3), re-applying 000035 restored all seven, and a `radclient` auth then returned `Access-Accept … Session-Timeout = 300`. Regression: `deploy/radius/aaa-grant-probe.test.sh`.

### AAA-02 — HIGH / credential leak at rest: `radpostauth` redaction silently does nothing

The entrypoint intends to blank the logged password:

```sh
-e "s/'%{User-Password:-%{Chap-Password}}'/'***'/g" \
-e "s/'%{User-Password}'/'***'/g" \
```

(`deploy/radius/docker-entrypoint.sh:215-220`)

FreeRADIUS 3.2.8 actually ships a **nested** translation: `'%{%{User-Password}:-%{Chap-Password}}'`. Neither pattern matches it. The live file in the running container still contains the original, and the boot log printed the success message anyway:

```
syntropy-radius: redacted User-Password in /etc/raddb/mods-config/sql/main/postgresql/queries.conf
```

Empirically confirmed — after real authentications, `radpostauth` held:

| username | pass | reply |
| :--- | :--- | :--- |
| `e_testvalid` | `TESTPASS1` | Access-Accept |
| `e_testexpired` | `TESTPASS2` | Access-Reject |

Every credential in cleartext, **including every failed/brute-force attempt**, in a table with no retention job. Combined with AAA-03 the plaintext stored is the voucher code, i.e. a live access credential, not just a password.

**Protocol note (pass 2).** This is cleartext, not a CHAP digest, because our own RouterOS bootstrap pins PAP: `login-by=http-pap,cookie,mac-cookie` (`services/api/internal/fleet/rsc.go:398,403`), and `fleet/hotspot_login.go:63` states "Chap vars are omitted on purpose — login-by is http-pap." MikroTik's default would have been CHAP. So the stock query's `%{%{User-Password}:-%{Chap-Password}}` always takes the cleartext branch in this deployment.

**Authority note (pass 2).** No FreeRADIUS documentation endorses logging passwords — the shipped config simply does it, i.e. we are inheriting a bad example rather than violating a documented rule. Removal is policy-driven, which matters for how strongly we justify it in the ADR.

**Open question:** fix the sed pattern, or set `postauth_query` explicitly in the repo's own sql config so we stop depending on upstream string shapes. The second is sturdier but means owning a query we currently inherit. The FreeRADIUS FAQ sanctions exactly this override (`postauth_query = "INSERT into radpostauth …"`), and the stock v3.2 statement is confirmed as:

```
INSERT INTO ${..postauth_table} (username, pass, reply, authdate ${..class.column_name})
VALUES('%{User-Name}', '%{%{User-Password}:-%{Chap-Password}}', '%{reply:Packet-Type}', '%S.%M' ${..class.reply_xlat})
```

Note also that the current sed *replaces with `'***'` but keeps the column*, so a repo-owned query could instead omit `pass` entirely and let it default to `''` — cleaner for the NDPR story, but it changes what our own support tooling can see.

> **Fixed 2026-10-03 (D2 = b).** `deploy/radius/raddb/mods-available/sql` now owns the statement: `post-auth { query = "INSERT INTO ${..postauth_table} (username, reply, authdate) VALUES ('%{User-Name}', '%{reply:Packet-Type}', '%S.%M')" }` — the `pass` column is left to its `''` default, and the broken sed plus its lying "redacted User-Password" log line are gone. `patch-sql-queries.sh` deletes the upstream top-level `post-auth` section so ours is the only one, because FreeRADIUS resolves a query by *first* match and the `$INCLUDE` comes first; a leftover would have kept leaking. **Trap found while implementing:** `accounting{}` contains an *indented* `post-auth` subsection that inserts into `radacct` — a strip that allowed leading whitespace ate 343 lines of accounting queries from the shipped file, so the pattern is anchored to column 0 and the regression test asserts the nested subsection, `start`, `interim-update` and `stop` all survive. The entrypoint now fails the boot (not warns) if a top-level `post-auth` section or any `User-Password` translation is still reachable, including the case where `queries.conf` is not writable and patching silently skips. `000036_aaa_radpostauth_purge_password.up.sql` blanks already-stored cleartext while keeping the username/reply/authdate trail. Verified live on the rebuilt image: accept + wrong-password reject both logged to `radpostauth` with `pass = ''`, and a start/interim/stop accounting sequence still folded 4 GiB words correctly (`acctinputoctets = 18414369184`). Regression: `deploy/radius/patch-sql-queries.test.sh`. The "what support tooling can see" worry turned out to be empty: the only two readers (`internal/health/handler.go:100-106`, `internal/radiusops/service.go:213-218`) aggregate `reply` and `authdate` and never touch `pass`.

### AAA-03 — HIGH / design drift: the voucher code *was* the RADIUS password, contradicting the security design (fixed — D3 / ADR 0012)

`radiuswriter/provision.go:136-141` sets `password = snapshotVoucherCode(snap)` for voucher-sourced entitlements, then writes it as `Cleartext-Password` (`:184`) and passes the same value to RouterOS socket provisioning (`:206`).

This contradicts documented intent:

- `docs/design/2026-08-03-syntropy-security-design.md:580` — Phase 1 checklist item, still unchecked: `` `e_<uuid>` + **random password**; Session-Timeout remaining ``
- Same doc, asset table (`:67`): voucher codes are "Memory/print once; **hash at rest**" — they are hashed in `vouchers.code_hash`, but then re-materialise as the AAA secret.
- `docs/audits/2026-09-26-routeros-hotspot-best-practices.md:341` asserts "Per ADR 0006 the code is display/restore only — never the AAA key." **ADR 0006 does not say that** and never discusses password derivation. That audit cites authority that doesn't exist; the real authority is the security-design checklist above.

Consequence, verified: a code that has already been spent keeps working as a credential. `resumeRedeemed` (`agents/service.go:793-866`) checks org, same-router, and `SessionStillValid` — **no MAC, phone, or token check** — and re-binds whatever MAC presents (`:863`). I confirmed a fully-redeemed single-use code resumed with `restored: true` from four different MACs. A photographed or discarded ticket therefore grants the remaining session to anyone.

By contrast `resumeMatchingGrant` (`:699-769`) *does* bind by device via `PickVoucherResume` (`agents/voucher_resume.go:18-48`). The two resume paths disagree on device binding, and ADR 0006 §4 says restore should use "token (+ optional phone OTP)". No test covers `resumeRedeemed` device binding (`agents/resume_test.go` only exercises `SessionStillValid`).

**Research constraint that shapes any fix.** Switching to an hashed secret is not available to us: MikroTik hotspot authenticates by PAP, and per the FreeRADIUS FAQ CHAP likewise forces the server to hold the password in order to compute the challenge response — a leaked host yields "ALL passwords of ALL users". So cleartext in `radcheck` is structural for this NAS. The fixable part is **decoupling the cash-equivalent code from the AAA secret**, so a leaked/brute-forced code cannot log in. Cost to note: `RedeemVoucher`/`resumeMatchingGrant`/`resumeRedeemed` currently short-circuit the reveal by returning `grouped` as `out.Password` (`agents/service.go:557`, `:751`, `:795`), while `RevealHotspotLogin` already reads `radcheck.Cleartext-Password` (`provision.go:306-352`). Decoupling therefore means routing those three returns through the existing reveal path rather than inventing one — plus a decision on whether attendants still need to read the password aloud from a ticket.

**Correction (pass 2) — the cleartext is our choice, not the protocol's.** I overstated the constraint. Two facts change the framing:

- MikroTik's RADIUS client defaults to **CHAP**, but our own bootstrap pins `login-by=http-pap,cookie,mac-cookie` (`fleet/rsc.go:398`), so we are on PAP by decision.
- Under PAP the server does **not** need the plaintext: the FreeRADIUS FAQ states the advantage of PAP is precisely "you don't store cleartext passwords on your system" (check the submitted password against a salted hash). CHAP is the method that forces reversible storage — and CHAP here would additionally expose the response to offline cracking if RADIUS/UDP crosses a network.

So hashed-at-rest AAA credentials *are* technically reachable for RADIUS-mode routers. What blocks it is our own feature set, not the airtime: socket-mode provisioning pushes the password to the RouterOS API (`provision.go:206`), and both the portal reveal and the attendant-with-a-ticket flow need a human-readable secret. That makes cleartext-in-`radcheck` a **product decision to ratify or retire**, rather than a structural inevitability — and it is the crux of the AAA-03 decision below.

> **Fixed 2026-10-03 (D3 = b, recorded as [ADR 0012](../adr/0012-voucher-code-not-aaa-secret.md)).** The printed code no longer authenticates. `provision.go` mints `randomPassword(16)` (base64url, ≈96 bits) and `snapshotVoucherCode` is deleted, so no path derives an AAA secret from a voucher code again. **Mint-once-reuse-forever** is load-bearing, not tidiness: the block reads the existing `Cleartext-Password` for that `e_<uuid>` from `radcheck` before generating, otherwise a renewal, an upgrade, or a re-provision after `radcheck` was wiped would silently rotate credentials the customer had already been shown. The three short-circuit returns named in the research constraint now go through the stored secret — `RedeemVoucher` and `resumeRedeemed` drop `out.Password = grouped`; `RedeemVoucher` reads the value back through the new `agents/service.go:hotspotPassword` after inline provisioning succeeds, while the two resume paths read `radcheck` inside the transaction they already hold (`service.go:761-766`, `:890-895`) and set `Ready = storedPw != ""`, so a resume whose `radcheck` row is gone returns not-Ready and reveals nothing. Either way the lookup is the one `RevealHotspotLogin` already used, so no second reveal path was invented. The takeover is closed: `resumeRedeemed` calls `MACBindingAllowsResume` (`agents/voucher_resume.go:39`) and returns `ErrForbidden` on a mismatch, which makes the two resume paths agree for the single-grant case as they already did under `PickVoucherResume`.
>
> **Verified live on dev (rebuilt api + worker images).** Issued single-use special `AAAUDIT03X`, redeemed from `AA:BB:CC:DD:EE:11` → `username e_b51ab9ee…`, `password 7eN_SwcXS8Lfgzz7`, `password == code? False`, `ready true`, `status active`. Then against the real FreeRADIUS server: that password → **Access-Accept**, the printed code `AAAUD-IT03X` → **Access-Reject**. Re-presenting the spent code from the same MAC → `restored: true` with the provisioned secret; from `11:22:33:44:55:66` → **403 `AUTH_FORBIDDEN`**. **Trap for the next person running this probe:** `radclient` will Access-Reject a *correct* password if the request omits `NAS-Identifier`, because provisioning writes it as a `==` check item — add `NAS-Identifier = syn-devtest-01` to the packet. Tooling note: in this build `-s` means "print summary", so the shared secret is either the trailing positional argument or `-S <file>`; passing it after `-s` makes radclient try to resolve it as a hostname and **echo it into stderr**, which is why the probe staged it in a `0600` file inside the container and sed-filtered the output.
>
> **Cost accepted.** The secret a customer sees is now random, so it can only come from a reveal (portal, attendant, or socket push) and can no longer be read off the ticket — a support-script change, since the paper is now a coupon, not a credential. And because `redeemFailed` counts `ErrForbidden`, a device-mismatch 403 consumes the per-code §5.2.2 backoff budget, so repeatedly presenting a lost ticket from new devices can throttle that code for up to an hour. That is the same budget a guesser of that code would hit, so it is not a new denial vector. **D3 option (c)** — hashed verifier secret, no re-reveal, no socket-mode reveal — remains a separate product decision and is *not* made here. Regressions: `agents/voucher_resume_test.go` (`TestMACBindingAllowsResume`), `radiuswriter/pap_contract_test.go`.

### AAA-04 — HIGH: public redeem endpoint was unthrottled against an offline-brute-forceable hash (fixed — both halves, §5.2.2 limiter + D4 keyed hash)

`POST /v1/portal/redeem` is served by `agents.Handler.Redeem` (`internal/agents/handler.go:400`), which has **no** limiter; the portal handler's `newRateLimiter(60, time.Minute)` (`internal/portal/handler.go:63`) protects different routes only. Measured: 40 wrong-code POSTs returned 40 `404`s and zero `429`s.

`code_hash` is a bare, unsalted SHA-256 of the normalised code (`agents/service.go:554`), indexed globally (`idx_vouchers_code_hash`). A DB leak is therefore an offline guessing contest, worst against AAA-05. Note the security design's "Portal rate limits enforced" checklist item (`:581`) is also unchecked.

**NIST makes this mandatory, not discretionary (pass 2).** SP 800-63B §5.1.2.1: "For look-up secrets that have less than 64 bits of entropy, the verifier SHALL implement a rate-limiting mechanism." Batch codes are **50 bits** at the 10-character default (see AAA-05's corrected table), so the codes we actually print fall under that SHALL. §5.2.2 sets the ceiling: "the verifier SHALL limit consecutive failed authentication attempts on a single account to no more than 100", with increasing backoff (a MAY technique, "e.g. 30 seconds up to an hour"). Note the `Nt = min(102, max(10, 1000/PV))` formula circulating in summaries was **dropped** from the final revision — it is not a requirement.

**Hashing is also non-conformant (pass 2).** SP 800-63B requires verifier-stored secrets below 112 bits to be **salted** and hashed (salt ≥ 32 bits). Our unsalted SHA-256 of a 50-bit secret does not meet that. A plain per-row salt breaks deterministic code lookup, so the practical conformant shape is a keyed/kms-peppered hash scoped per org (still a single equality lookup, using the existing `kms` package). That is a design decision, not a mechanical patch — it also interacts with AAA-07, because the lookup is currently global rather than per-org.

**Pass 4 correction — the clause is §5.1.2.2, and the LLD already asked for this.** Read against the published text, the storage rule sits in **§5.1.2.2 "Look-up Secret Verifiers"**, not §5.1.2.1 (which is issuance and carries the "at least 20 bits of entropy" line pass 2 relied on). §5.1.2.2 says: *"Verifiers SHALL store look-up secrets in a form that is resistant to offline attacks. Look-up secrets having at least 112 bits of entropy SHALL be hashed with an approved one-way function… Look-up secrets with fewer than 112 bits of entropy SHALL be salted and hashed using a suitable one-way key derivation function… The salt value SHALL be at least 32 bits in length…"* Separately — and this makes AAA-04 a drift finding like AAA-03, not a new idea — `docs/design/lld/2026-08-03-syntropy-lld-critical-modules.md:1381` already specified `code_hash=SHA256(code||pepper)` for exactly this INSERT. The implementation shipped the bare sha256 and nothing noticed.

> **Fixed 2026-10-03 — the throttling half (D4's hashing half follows in the next block).** `services/api/internal/ratelimit/backoff.go` adds `FailureBackoff` in the §5.2.2 shape — 10 consecutive failures per authenticator, then 30 s doubling to a 1 h cap, hard ceiling 100 attempts, key count bounded so an attacker cannot grow the map — and `services/api/internal/agents/redeem_limit.go` wires two layers into `Handler.Redeem`: per code (the control the standard actually names) and per client IP at 30 failures / 10 min (the anti-spray layer). `httpx.ClientIP` was added for the second layer because the limiter keys must be per client, not per TCP connection.
>
> Only `VOUCHER_NOT_FOUND` and `ErrForbidden` are counted as failures. `VOUCHER_USED`, `SESSION_EXPIRED` and internal errors are not, so a customer retrying a spent ticket cannot self-lock, and an api outage cannot lock every code in the org.
>
> **Verified live** against the rebuilt `syntropy-dev-api` — the same probe that measured "40 POSTs → 40 × 404, zero 429s" at the top of this item:
>
> | Probe | Result |
> | :--- | :--- |
> | 11 attempts on one bad code | attempts 1–10 `404 VOUCHER_NOT_FOUND`, attempt 11 `429 REDEEM_THROTTLED` with `Retry-After: 30` |
> | Then a *different* bad code, same client | `404` — the code lock does not leak |
> | 33 distinct bad codes, same client | blocked on the 31st cumulative failure with "Too many attempts from here" — the spray ceiling is the §-independent layer doing its job |
> | Same moment, `X-Forwarded-For: 203.0.113.77` | `404` — per-client isolation, **and** the documented caveat: that header is the key, so it is only trustworthy behind Caddy |
> | Valid special code | `200`, entitlement provisioned — the throttle does not sit in the success path |
>
> Caveat recorded now because it will bite in production: both layers are **process-local**. `docker restart syntropy-dev-api` cleared them mid-verification. A single api replica is fine; a multi-replica deployment needs shared state (Postgres or Redis) before these budgets mean anything. Tests: `backoff_test.go` (schedule, reset, 100-attempt ceiling, key bounds) and `redeem_limit_test.go` (lock semantics, no echo of the submitted code).

> **Fixed 2026-10-03 — the hashing half (D4 = a).** `services/api/internal/voucherhash` hashes a normalised code under **HMAC-SHA256 with a per-org pepper**, the pepper derived by HKDF-SHA256 from the existing KMS master key with the org id as salt and `syntropy:voucher-code-pepper:v1` as info, so it cannot alias any other derived key. `vouchers.code_hash` still holds one 32-byte digest — same index, same `UNIQUE (org_id, code_hash)`, same equality lookup — and migration `000037` adds only a `code_hash_keyed` boolean saying which construction produced it. Issuance **fails closed** without a hasher (`Service.hashCode`) rather than quietly writing the weak form, and all three writers (batch, `InsertPaidVoucher`, `IssueSpecial`) set the flag.
>
> **What the standard does *not* get, stated plainly.** §5.1.2.2 wants a per-row random salt and a slow KDF. Neither is possible while redeem finds a voucher by hashing the code the customer typed — a per-row salt leaves no equality lookup at all. So the salt is the public org id, the secret is the pepper, and the function is fast. The real win is isolation: a table dump alone now yields nothing, and one org's pepper does not open another org's rows. The residual risk is explicit in the package doc — anyone holding **both** the master key and the table cracks codes at hash speed, exactly as before. Closing that means an HMAC that never leaves a KMS, which is bigger than D4.
>
> **The backfill constraint the decision warned about, and how it plays out.** A keyed digest cannot be computed from a bare sha256, so only rows that still hold `code_ciphertext` can be converted — which is every voucher that has never been redeemed. Two mechanisms cover the rest: `agents.BackfillKeyedHashes` (worker startup, batched 200, idempotent, stops on a page that converts nothing so un-openable rows cannot spin forever) and an **opportunistic upgrade in `RedeemVoucher`**, which holds the plaintext exactly once per code and rewrites the row under `FOR UPDATE`. A spent pre-D4 row therefore keeps its legacy digest until someone types the code again. That is survivable only because AAA-03 landed first: a spent code is no longer an AAA credential, so what such a row leaks is redemption history, not access. Order mattered.
>
> **Org scoping came along for free (AAA-07's first half).** Because the pepper needs the org *before* hashing, `RedeemVoucher` now resolves `router_slug → org_id` first and searches `WHERE org_id = $1 AND code_hash IN ($2, $3)`. The global lookup the audit flagged is gone: a code from another org is not found, instead of being read out of their row and rejected a few lines later.
>
> **Verified live on the rebuilt dev stack.** Worker startup logged `voucher code backfill converted=6` and all six pre-existing dev rows changed digest. An **independent Python re-implementation** of HKDF+HMAC over the container's master key reproduced both stored digests byte-for-byte — the construction is reproducible, not just internally consistent. Issued `HAPSQ-QJZ4V`: stored `3d480ea1…` while `sha256("HAPSQQJZ4V")` is `7b580d0a…`, `code_hash_keyed = t`, and it redeemed `200`. Hand-wrote a pre-D4 row (`LEGACY-TEST9`, bare sha256, no ciphertext so the backfill skips it): it redeemed `200` through the fallback and the row came back `code_hash_keyed = t` with a new digest, then resumed `restored: true` from the same MAC and `404 VOUCHER_NOT_FOUND` as `LEGACY-TEST8`. All four hash readers are covered: redeem (dual + upgrade), `portal.DetailedByCode` (`?code=` on `/v1/captive/{slug}/stats` resolved legacy-shaped, keyed-upgraded and freshly-keyed rows, and `connected:false` for a wrong code), and `radiuswriter.VoucherProofOK` (correct proof `200`, wrong proof `401`). **Probe trap:** the by-code session lookup lives in `SessionStats` (`/v1/captive/{slug}/stats?code=`), not `State` (`/v1/captive/{slug}`), which answers `captive:true` for every code and looks like a broken matcher when you hit the wrong one. Tests: `voucherhash/hash_test.go` (determinism, per-org isolation, ≠ bare sha256, master-key dependence), `agents/voucher_hash_test.go` (fail-closed issuance, org-scoped writes).

### AAA-05 — MEDIUM: no entropy floor on vanity codes, and the batch "digits" minimum was below it

Two separate defects, and the arithmetic in my first two passes was wrong on both. Measured against the alphabets that `codeformat.go` actually ships (`len()` of each constant, not a remembered Crockford definition):

**Corrected arithmetic (pass 3).** `charsetCrockford` is **32 symbols** — A–Z without I and O, digits 2–9 — so 5.00 bits/char exactly. It is not the 31-symbol set pass 2 assumed, and the difference is what makes the old conclusion wrong:

| Code | Candidates | Entropy | vs 20-bit floor | vs 64-bit "no rate limit needed" line |
| :--- | :--- | :--- | :--- | :--- |
| special, 4 chars (old `IssueSpecial` min) | chosen by a person, not drawn | **unmeasurable** | **cannot be shown to pass** | rate limiting mandatory |
| batch, 6 chars, `charset: "digits"` (min allowed) | 10⁶ = 1.0×10⁶ | **19.9 bits** | **fails** | rate limiting mandatory |
| batch, 6 chars, crockford | 32⁶ | 30.0 bits | passes | rate limiting mandatory |
| batch, 10 chars (default) | 32¹⁰ | **50.0 bits** | passes | rate limiting mandatory |
| batch, 13 chars | 32¹³ = 2⁶⁵ | 65.0 bits | passes | clears the 64-bit line |

Pass 2 said "**no realistic voucher code reaches 64 bits**". That was an artefact of the wrong 31-symbol alphabet: 13 Crockford characters do reach 65 bits, and the format already allows lengths up to 16. So a long random batch code *could* opt out of §5.1.2.1's rate-limiting SHALL on entropy alone.

We should not, and the reason is the distinction the table's first row makes. Rate limiting stays because:

- special/vanity codes are **operator-chosen** — someone types `SUMMER`, `2026`, or a phone number. Multiplying out an alphabet size tells you nothing about a string a human picked, so there is no defensible entropy claim to trade against the requirement.
- batch codes are randomly generated but get **printed, photographed, and handed to shopkeepers**, and codes leak through reseller integrations; the 10-char default is 50 bits, under the line.
- §5.2.2's 100-attempt budget is about the *verifier*, not the secret's bit count. Keeping the limiter is cheap; being unable to prove the exemption is not.

The two fixes that do follow from the corrected numbers:

1. **Special codes get a length floor (D5 = 8).** Not because 8 crockford chars = 40 bits — because 8 characters is enough that even an all-digit, digits-only choice (10⁸ = 26.6 bits) clears the 20-bit floor. The floor is what makes the human-chosen case provable, and 8 still prints and reads aloud fine.
2. **A new finding pass 2 missed:** batch codes with `charset: "digits"` at the 6-character minimum are **19.9 bits — below the floor**, and "Digits only" is an option in the admin voucher dialog. Fixed by a per-charset minimum length (`agents/codeformat.go`, `minCodeLength`) that keys off the actual alphabet size, mirrored in `apps/web/src/lib/validation/voucher.ts` so the UI doesn't offer a sub-floor combination the server would silently override.

> **Fixed 2026-10-03 (D5 = 8, plus the digits clamp).** `IssueSpecial` rejects normalised codes shorter than 8 characters; `NormalizeCodeFormat` raises the *random body* length to whatever the chosen charset needs for the 20-bit floor, leaving 6 alone for crockford/letters/alphanumeric and lifting `digits` to 7. Verified live: `POST /v1/vouchers/special {"code":"AB12"}` → `400 AGENT_INVALID_REQUEST`, `{"code":"AAAUDIT04X"}` → `201`; and `POST /v1/vouchers/batches` with `format {length:6, charset:"digits"}` returned `0306179` and `1281262` — seven digits, not six. The client-side `voucherFormatSchema` now refuses the sub-floor combination outright.
>
> One live-test artefact worth keeping so nobody re-reads it as a bug: `unit_price_kobo` is validated against the package price (`DebitTotal`), so issuing with a made-up price returns `AGENT_INVALID_REQUEST`. The admin UI sends `0` and the server uses the package price; the floor work above had nothing to do with that rejection.

### AAA-06 — LOW: modulo bias in code generation (not in the default alphabet)

`Generate` mapped random bytes with `int(body[i]) % len(alpha)`. Pass 2 claimed this made "the first 8 letters ~12% likelier" for Crockford; that was wrong in both directions — 256 % 32 = 0, so **the default Crockford set was never biased**. The bias lived in the other charsets: `letters` (26) left 256 % 26 = 22 of 26 symbols with a free extra pass over the alphabet, ~11% likelier per position, and `digits` (10) and `alphanumeric` (36) were also affected. A real, if modest, shrink of the search space for anyone who picks a non-default charset. Rejection sampling (discard bytes ≥ 256 − 256 % size) is the standard fix and is what `randomAlphabetIndexes` now does.

Two implementation traps worth recording, both found by testing rather than reading:

- `keep` must be an `int`, not a `byte`: `byte(256 - 256 % 32)` wraps to 0 for the default charset, which rejects *every* byte and spins forever. The first version of the fix hung `TestGenerateCodeCrockfordLength`; the shipped file only passes because the divisor check runs on the real 32-symbol set.
- The bias was invisible to the existing tests because they only ever exercised the unbiased charset. The regression test now draws 62 000 samples over both a biased size (26) and an unbiased one (32).

> **Fixed 2026-10-03.** `randomAlphabetIndexes` in `agents/codeformat.go` does the rejection sampling, and the three dead `charset*` constants that *caused* pass 2's arithmetic error (`charsetAlphanumeric`, `charsetLetters`, `charsetDigits` — lookalike-stripped variants no code path used, while `alphabet()` served the `…Full` sets) are deleted, so the only alphabets in the file are the ones actually generated from. Not observable in a live redeem; covered by the two tests above.

### AAA-07 — LOW: global (not per-org) code lookup + no sweep of expired-unused vouchers

Uniqueness is `(org_id, code_hash)` but redeem looks up `code_hash` globally (`agents/service.go:572-576`), so an identical code in two orgs resolves to an arbitrary row and is only caught later by the router-org check. Separately, nothing ever moves `unused` + past-`expires_at` vouchers to a terminal state, so they stay redeemable-looking in the table and skew batch reporting.

> **Half fixed 2026-10-03 (the lookup, as a side-effect of D4 / AAA-04).** Org scoping came along for free rather than by design: the pepper is derived *from* the org id, so the code cannot be hashed until the org is known. `RedeemVoucher` now resolves `router_slug → org_id` first and searches `WHERE org_id = $1 AND code_hash IN ($2, $3)`, which means a code belonging to another org is simply not found — no row of theirs is read at all. The old `rOrg != orgID → ErrForbidden` branch is gone, and cross-org codes now 404 like any unknown ticket. The same scoping applies to `portal.DetailedByCode` and `radiuswriter.VoucherProofOK`.
>
> **Still open:** the expired-unused sweep. Nothing yet moves `unused` vouchers past `expires_at` to a terminal state, so batch reporting still counts dead tickets as live. Note the two halves are unrelated in cost — the lookup fix was forced by the hashing change, while the sweep needs a new job and a state decision (`expired` vs `cancelled`, and whether an admin can revive one).

### AAA-08 — LOW: no retention for `radcheck` / `radacct` / `radpostauth`

Time-expired entitlements deliberately keep `radcheck` rows so `Expiration` blocks reconnects without a "user vanished" race (`outbox/worker.go:408-415`) — correct reasoning, but there is no later purge, so cleartext credentials accumulate forever alongside AAA-02's `radpostauth` growth.

---

## 3. Explicitly not problems (checked so we don't "fix" them)

- `Simultaneous-Use` + `Port-Limit` are written **and** `session { sql }` is enabled, which the FreeRADIUS FAQ identifies as the prerequisite for SQL-backed simultaneous-use to be honoured at all.
- `Acct-Interim-Interval 60` is not noise — it feeds `simul_count_query`'s 90-second freshness window (`patch-sql-queries.sh:38-40`, HP-06) and octet folding in acctsync.
- `radreply_auth` as a view recomputing `Session-Timeout`/FUP rate is good design; the only defect is its missing grant (AAA-01).
- Expiration date format and `:=` operators are correct (proven live, §1.1b).
- `read_clients = no` plus the documented `0.0.0.0/0` catch-all is a deliberate CGNAT trade-off whose compensating control (`radcheck` `NAS-Identifier ==`) is proven working (§1.1b). Worth a separate look at per-NAS secrets, not part of this audit.

---

## 4. Suggested order (**1–4 are done**, see each item's "Fixed" note; 5 is partly open)

1. **AAA-01** — restore AAA service; decide migration vs. healthcheck-with-real-query so a permission gap cannot ship again. Nothing else matters while logins are rejected.
2. **AAA-02** — stop writing plaintext credentials to `radpostauth`; own the query instead of pattern-matching upstream.
3. **AAA-04 + AAA-05** — rate-limit redeem and raise the special-code floor; these two together are what make the hash guessable.
4. **AAA-03** — decouple code from AAA secret; needs a UX decision about attendant/portal reveal first, and one ADR correcting the false ADR-0006 citation. Done as **ADR 0012**; the false citation is annotated in place at `docs/audits/2026-09-26-routeros-hotspot-best-practices.md:341`.
5. **AAA-06/07/08** — hygiene, batchable.

Further research wanted before 1–4: per-NAS RADIUS secrets vs the catch-all client, whether RouterOS in this deployment can use anything stronger than PAP, a target voucher code entropy standard, and how other RADIUS-backed hotspot platforms handle spent-ticket credential revocation.

### 4.1 Research pass 2 answers (primary sources)

| Open question | Answer | Effect on the plan |
| :--- | :--- | :--- |
| Entropy target for voucher codes | NIST SP 800-63B §5.1.2.1: look-up secrets SHALL have ≥ 20 bits; < 64 bits ⇒ rate limiting SHALL | AAA-04 becomes mandatory, not "nice to have". Pass 2's "no realistic length clears 64 bits" was **wrong** (see AAA-05 pass 3): 13 Crockford chars = 65 bits. The limiter still ships because vanity codes have no provable entropy and printed codes leak. The real floor gap was `charset: "digits"` at 6 chars = 19.9 bits. |
| Throttling numbers | §5.2.2: ≤ 100 consecutive failed attempts per authenticator, increasing backoff (30 s → 1 h). The `Nt = min(102, max(10, 1000/PV))` formula is **not** in the final spec. | Gives a concrete, defensible limiter budget for AAA-04. |
| Hashing at rest | Secrets < 112 bits SHALL be **salted** + hashed (salt ≥ 32 bits) | Our unsalted `sha256(code)` is non-conformant; needs a keyed/per-org pepper that keeps lookup deterministic (new design decision, see D4). |
| Can we beat PAP? | Hotspot supports `http-pap` / `http-chap` / cookie / mac; **no MS-CHAP, no EAP for hotspot logins**. We pin `http-pap` ourselves (`rsc.go:398`). | No tunnel-based upgrade path. But PAP *does* allow hashed storage (FAQ), so cleartext-at-rest is our product choice, not a protocol limit — see AAA-05/AAA-03 corrections. |
| CHAP as an alternative | CHAP requires the server to hold the reversible password, and its response is offline-crackable if RADIUS/UDP crosses a network | Explicitly **rejected** as a "fix" for cleartext storage — it makes things worse. |
| `radpostauth` cleanup mechanism | FAQ sanctions overriding `postauth_query`; stock v3.2 statement confirmed verbatim (AAA-02). No doc blesses logging passwords. | AAA-02 should own the query in repo config instead of sed-matching upstream strings. |
| `0.0.0.0/0` catch-all client | FreeRADIUS treats the wildcard client as a commented **example**, recommends ≥ 16-char random secret per client, and warns against RADIUS/UDP over the open Internet | AAA-01's compensating control (`NAS-Identifier ==`) works, but per-NAS secrets are the documented practice; tracked as a follow-up, out of this audit's scope. |
| Healthcheck gap | `deploy/radius/healthcheck.sh` only checks the `freeradius` PID is alive | Confirms AAA-01 could ship unnoticed: nothing exercises a real authorize query. Strengthens option (c) in D1. |

### 4.2 Decisions needed before code

**Decided 2026-10-03** (user approved the recommended option in each case; implementation is now in progress against these):

- **D1 = (a) + (c)** — migration `000035` granting `SELECT` on `radreply_auth` by role prefix, **plus** a radius healthcheck that runs a real authorize query so a missing grant fails loudly.
- **D2 = (b)** — repo-owned `postauth_query` that does not write the password.
- **D3 = (b)** — mint a random per-entitlement password; the voucher code only redeems and never authenticates; reveal goes through the existing `RevealHotspotLogin`. Socket mode and re-reveal keep working. `(c)` (no cleartext at rest) explicitly deferred as a product decision. **Implemented and verified live; recorded as [ADR 0012](../adr/0012-voucher-code-not-aaa-secret.md).**
- **D4 = (a)** — KMS-peppered keyed hash for `code_hash`, accepting the backfill cost. **Implemented and verified live; see AAA-04's fourth "Fixed" note and §5's D4 footprint.**
- **D5 = 8** (not asked; taken from this doc's recommendation) — `IssueSpecial` floor raised from 4 to 8 chars.

Rationale recorded where it changes behaviour: D3 leaves `Cleartext-Password` in `radcheck` but makes it unrelated to the printed code, which is what actually kills the photographed-ticket attack. D4 needs dual-hash lookup during backfill because redeemed vouchers have had their KMS ciphertext nulled and their codes can never be recovered — see AAA-04 for the migration consequence.

Original option matrix, kept for the record:

| ID | Decision | Options | My read |
| :--- | :--- | :--- | :--- |
| **D1** | How AAA-01 is fixed so it cannot recur | (a) migration `000035` granting by role prefix, (b) extend 000033, (c) healthcheck/CI that runs a real authorize query | (a) **plus** (c). (a) alone leaves the same class of bug one view away from recurrence; (c) is what actually protects paying users. |
| **D2** | How AAA-02 is fixed | (a) correct the sed pattern, (b) repo-owned `postauth_query` without the `pass` value | (b). (a) re-couples us to an upstream string shape that already fooled us once, and its success log line lied. |
| **D3** | AAA-03 scope — how far to decouple the printed code from the AAA secret | (a) keep code-as-password, only close the device-binding hole in `resumeRedeemed`; (b) mint a random per-entitlement password, code becomes redeem-only, reveal goes through the existing `RevealHotspotLogin`; (c) (b) **and** stop storing cleartext (hashed `radcheck`), dropping re-reveal + socket-mode reveal | (b) is the real fix at moderate cost. (c) breaks the attendant-with-a-ticket flow and socket provisioning — needs a deliberate product call, not a refactor. (a) alone leaves cash-equivalent codes live in `radpostauth` and on discarded paper. |
| **D4** | Whether to salt/pepper `code_hash` per NIST | (a) KMS-peppered keyed hash per org, (b) leave unsalted and rely on AAA-04 throttling | (a) is what the standard says; (b) is a defensible risk acceptance if we document it, since (a) touches every existing row and any reseller integration. |
| **D5** | AAA-05 floor | minimum special code length: 6, 8, or keep 4 with a warning | 8. Not for the 40 bits it would carry if a person chose uniformly at random — they don't — but because 8 characters clears the 20-bit floor even for the worst case an operator can pick (all digits, 10⁸ = 26.6 bits), and it still prints and reads aloud. Batch codes needed a separate fix: the per-charset minimum that raises `digits` from 6 to 7. |

---

### 4.3 Follow-ups found *while* fixing, deliberately not fixed in this pass

- **Most limiter keys are per-connection, not per-client.** `httpx.ClientIP` was added for the redeem throttle, but 15 older call sites still key on raw `r.RemoteAddr`, which Go formats as `IP:port` — so a customer who retries from a new TCP connection gets a fresh budget. Sites: `cmd/api/main.go:219,288`, `internal/portal/handler.go:82,140,207,290,474,492`, `internal/portal/captive.go:366,589`, `internal/auth/handler.go:39,69`, `internal/agents/handler.go:29`. Two local helpers already disagree about how to strip the port (`portal/handler.go:562` `observedIP` vs `portal/captive.go` `clientIPFromRequest`, which also trusts `X-Forwarded-For`) and should collapse onto `httpx.ClientIP`. Not changed here because tightening them shrinks the effective budget under CGNAT, where a WISP's customers share public IPs — that is a capacity decision, not a bug fix, and getting it wrong locks paying users out of the portal.
- **Per-NAS RADIUS secrets** vs the `0.0.0.0/0` catch-all client (pre-existing follow-up, still open).
- **D3(c) — no cleartext at rest** (deferred product decision; socket-mode push and attendant reveal both need the readable secret).
- AAA-07's expired-unused sweep and AAA-08 (retention purge) remain queued from §4's order. AAA-07's per-org lookup half is done (see AAA-07, as a side-effect of D4).

---

## 5. Test-data footprint of this audit

Created and left in the dev DB: site **"Dev Site"** and router **`dev-test`** (nas `syn-devtest-01`, org `6ef93376…`) — needed because the admin org previously had no router, so no redeem could succeed at all. The `GRANT SELECT ON radreply_auth TO syntropy_radius` from AAA-01 is applied to dev only.

Deleted after testing: the synthetic `AAAUDIT1` / `AUDITMULTI1` / `RACETEST77` vouchers, their entitlements, session bindings, outbox rows and `radcheck`/`radreply` rows, plus all `e_test*` rows and `radpostauth` entries. Remaining: the "Hourly Surf" package and its 5-code batch, still unused and voidable from the admin UI.

**AAA-04/05/06 verification footprint (same day).** Created, then deleted: the `AAAUDIT04X` special voucher, the two-code `digits` batch that proved the length clamp, the entitlement it redeemed into (`e_ecc7b3c6…`), its session binding, its 8 outbox rows and its `radcheck`/`radreply` rows, plus the two emptied `voucher_batches` rows. The bad-code probes (`ZZZZ9999NONE`, `SPRAY…`) never reached a voucher row, so nothing was left behind by them. Dev `schema_migrations` is now at **36** — the rebuilt api image applied 000034/000035/000036 on startup, replacing the manual `psql` application noted in the first draft of this audit.

**AAA-04 (D4) verification footprint (same day).** The first thing this migration did to dev was *not* reversible: it rewrote the `code_hash` of the **6 pre-existing unused dev vouchers** from bare `sha256` to the keyed form, in place, via the worker's background backfill (`converted=6`). Those codes were still recoverable from `code_ciphertext`, which is exactly why the backfill had to run while they were unused. Created and then deleted: the fresh batch code `HAPSQ-QJZ4V` (`cbbcc0ee…`) — stored `3d480ea1…` against `sha256(HAPSQQJZ4V) = 7b580d0a…`, which is the whole point of the change in two numbers — and two hand-made legacy-shaped rows, `a0000000-…0001` (`LEGACYTEST9`) and `a0000000-…0002` (`OLDSTYLE1`), used to prove the dual read and the in-redeem upgrade (`LEGACYTEST9` matched on the bare digest, was rewritten to `a5d919d8…`, then still redeemed with `restored:true`). Also removed afterwards: entitlements `2866fb55…`/`d04a529c…`, batch `f34ff82e…`, 29 `outbox` rows, 16 `radreply` and 8 `radcheck` rows. The independent check was a Python re-implementation of HKDF-SHA256 + HMAC that reproduced both stored digests byte-for-byte, so the construction is reproducible from the docs rather than merely self-consistent with the Go code. Dev `schema_migrations` is now at **37** (verified with `SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`). After teardown the table holds exactly those 6 pre-existing rows, all `status = unused` and all `code_hash_keyed = true`.

**AAA-03 verification footprint (same day).** Created, then deleted: the single-use special voucher `AAAUDIT03X` (`c858feff…`), the entitlement it redeemed into (`b51ab9ee…`), its session binding, the 4 `radcheck` and 8 `radreply` rows provisioning wrote, its 13 `outbox` rows (all `status = done`, so none was mid-flight), and the 6 `radpostauth` rows the four `radclient` probes generated. **Two traps in the teardown:** `vouchers.redeemed_entitlement_id` is a FK, so `vouchers` must be deleted *before* `entitlements` — the reverse order aborts the whole transaction with nothing applied; and `outbox` does not carry an `entitlement_id`/`voucher_id` column, it keys on `aggregate_id`, so a column-name lookup finds nothing and the rows silently survive. Verified after cleanup: zero rows for either id, zero `e_%` rows in `radcheck`, zero `AAAUDIT*/SPRAY*/RACE*` `code_hint`s. Still left in dev from this audit: the "Dev Site" / `dev-test` router and the "Hourly Surf" package.

---

## Sources

Primary / standards:

- [NIST SP 800-63B, Digital Identity Guidelines — Authentication and Lifecycle Management (§5.1.1.1 memorizable secrets, §5.1.2.1 look-up secrets, §5.1.3.2 out-of-band secrets, §5.2.2 throttling)](https://pages.nist.gov/800-63-3/sp800-63b.html)
- [MikroTik Help — HotSpot / Captive portal (`login-by` methods)](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)
- [MikroTik Help — RADIUS (hotspot uses CHAP by default, PAP if unencrypted passwords enabled, no MS-CHAP; attributes sent)](https://help.mikrotik.com/docs/spaces/ROS/pages/328097/RADIUS)
- [FreeRADIUS `chap` module reference (CHAP requires Cleartext-Password; CHAP-Password crackable in transit)](https://networkradius.com/doc/current/raddb/mods-available/chap.html)
- [FreeRADIUS shipped PostgreSQL `queries.conf`, v3.2.x branch (stock post-auth INSERT)](https://github.com/FreeRADIUS/freeradius-server/blob/v3.2.x/raddb/mods-config/sql/main/postgresql/queries.conf)

Further reading:

- [FreeRADIUS FAQ — password storage, PAP can avoid cleartext, CHAP cannot, Simultaneous-Use `session{}` requirement, `postauth_query` override](https://wiki.freeradius.org/guide/FAQ)
- [FreeRADIUS 4.0 PAP module documentation](https://www.freeradius.org/documentation/freeradius-server/4.0.0/reference/raddb/mods-available/pap.html)
- [FreeRADIUS password storage methods](https://freeradius.org/documentation/freeradius-server/3.2.11/concepts/modules/ldap/password_storage.html)
- [radpostauth logging of bad passwords (freeradius-users)](https://lists.freeradius.org/hyperkitty/list/freeradius-users@lists.freeradius.org/message/HME5TJ4AYMKNXKBAFXHZ3KN2AIC4L7Z3/)
- [Capturing Access-Reject data in radpostauth](https://freeradius-users.freeradius.narkive.com/aLcf7bKP/capturing-access-reject-data-in-the-radpostauth-table)
- [Captive portal security best practices](https://cloud4wi.ai/blog/captive-portal-security-best-practices/)
- [Securing a Wi-Fi captive portal](https://www.cloudi-fi.com/blog/7-ways-to-secure-your-wifi-captive-portal)
- [FreeRADIUS implementation, ch. 5 — basic authentication methods](https://www-fr.networkradius.com/doc/FreeRADIUS-Implementation-Ch5.pdf)
