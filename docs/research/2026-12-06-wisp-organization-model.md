# WISP Organization Model — Operational Best Practices

- **Date:** 2026-12-06
- **Scope:** External primary-source research on how a WISP/hotspot **operator company** should be represented so operations (identity, money, brand, network, compliance) stay consistent. Sources: TM Forum SID, WISP OSS/BSS vendor docs (Splynx, Sonar, Powerlynx), Stripe/Paystack merchant docs, WorkOS tenancy, IANA tz, Nigerian NCC/NDPC. No production inspection. No live-org access. This file does **not** change schema.
- **Reading convention:** **Documented fact** means the linked source states the behavior. **Recommendation** is a Syntropy-facing implication derived from those facts; it is not a vendor claim. **Not found** is this review’s public-documentation result, not proof a product lacks a feature.
- **Current Syntropy row (for gap comparison only):** `organizations` is the tenancy root (`id`, `name`, `status`, `grace_policy`, RADIUS secret envelope, voucher device policy, soft-delete/purge). Membership, Paystack, comms, platform subscription, limits, and network profile are satellite tables. One organization = one company.

## Executive findings

1. **Split Party from Role from Tenant.** TM Forum SID stores name, address, and contact on **Party** (Individual or Organization) and treats Customer / Service Provider as **PartyRole**. The same legal company can play several roles; do not hard-wire “customer” or “operator” into the person/company record ([TM Forum SID overview](https://web.tmforum.org/oda/information-systems/information-framework-sid), [Figure C.01 Customer as PartyRole](https://www.tmforum.org/MODA/EARoot/EA4/EA2/EA3/EA1/EA1053.htm), [SAP Telco Party Management](https://help.sap.com/docs/TELCO_ACCELERATOR/32f0086927f44c9ab1199f1dab8833cd/c28a207192be45be845984101d97d53f.html)).
2. **The operator company is a commercial identity, not only a tenancy UUID.** Mature WISP products put **legal/trading name, address, phone, website, tax ID, logo, invoice payee, and portal URL** on the company record because those values appear on money documents and customer communications ([Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup), [Splynx initial configuration](https://deploy.splynx.com/basic-configuration/initial-steps/)).
3. **Company ≠ location ≠ NAS ≠ subscriber.** Splynx: Company Information → Locations (tax/segmentation) → Partners → Administrators. Powerlynx: Location (venue, timezone, splash, plans) → Hotspot (NAS). Sonar: Company (billing brand) → Account (subscriber) → Network Site (tower/POP) ([Splynx](https://deploy.splynx.com/basic-configuration/initial-steps/), [Powerlynx locations](https://docs.powerlynx.app/system/locations.html), [Powerlynx FAQ](https://docs.powerlynx.app/faq.html), [Sonar network sites](https://sonarsoftware.helpjuice.com/en_US/networking/network-sites-overview)).
4. **Trading name and legal name are different fields.** Sonar’s company **Name** is the operating name; **Checks Payable To** is the legal payee on invoices. Paystack treats a different legal entity as a **new business** with its own API keys, compliance, and payouts ([Sonar](https://docs.sonar.expert/companies/basic-company-setup), [Paystack add a business](https://support.paystack.com/en/articles/10643330)).
5. **The guest’s merchant of record must be the WISP, not the SaaS platform.** Stripe: for SaaS where the connected account sells to end customers, the connected account is MoR; checkout, receipt, statement descriptor, and dispute owner must name the same entity ([Stripe MoR](https://docs.stripe.com/connect/merchant-of-record)). Paystack keys authenticate **one integration**; each business keeps its own keys and webhooks ([Paystack authentication](https://paystack.com/docs/api/authentication), [Paystack add a business](https://support.paystack.com/en/articles/10643330)).
6. **Tenant owns data; members are seats.** WorkOS: an Organization is the B2B tenant; when a member leaves, resources stay with the organization. Users may belong to many organizations via memberships. Roles live in the application database ([WorkOS Users and Organizations](https://workos.com/docs/authkit/users-organizations)).
7. **Timezone is an IANA zone id, currency is ISO 4217 + integer minor units.** Store `Africa/Lagos`, not `WAT` or `+01`. IANA tz is the civil-time source used by POSIX, Java, browsers ([IANA tz](https://data.iana.org/time-zones/tz-link.html)). Dynamics GP: functional currency cannot change after posted transactions ([Microsoft](https://github.com/MicrosoftDocs/SupportArticles-docs/blob/main/support/dynamics/gp/set-up-a-company-management.md)).
8. **Nigerian operations need legal identifiers off the tenancy UUID.** NCC class and individual licences require CAC incorporation (or business name for class) and a tax clearance certificate ([NCC licence requirements](https://ncc.gov.ng/frequently-asked-questions/what-are-requirements-obtaining-licence)). NDPA requires the controller to identify itself to data subjects ([NDPC](https://ndpc.gov.ng/)).

## 1. Layered model (what “organization” actually is)

Industry practice uses **four layers**. Mixing them on one row is the usual failure.

| Layer | What it is | Typical record | Must not be confused with |
|---|---|---|---|
| **Party** | The legal or natural person | Name, identifiers, addresses, contacts | The role they play today |
| **Party role** | Service Provider, Customer, Partner | Role + agreement | The person/company itself |
| **Tenant / company** | The WISP that owns the ledger, brand, and merchant keys | SaaS org / Sonar Company / Splynx instance+partners | A venue or a guest |
| **Place of operations** | Site, location, tower, NAS | Splynx Location, Powerlynx Location, Sonar Network Site, Syntropy `sites`/`routers` | The company |

**Documented facts**

- SID domains include Customer, Product, Service, Resource, Business Partner, Enterprise, Common. SID answers *what*; eTOM answers *how* ([TM Forum SID](https://web.tmforum.org/oda/information-systems/information-framework-sid)).
- Customer data such as name, address, phone, fax, email lives on Party. Customer is a subclass of PartyRole so a party is not hard-wired as “always a customer” ([Figure C.01](https://www.tmforum.org/MODA/EARoot/EA4/EA2/EA3/EA1/EA1053.htm)).
- ServiceProvider is “an organization or individual which offers products to others in exchange for payment” ([TM Forum Enterprise Roles](https://www.tmforum.org/MODA/EARoot/EA4/EA2/EA10/EA1/EA6116.htm)).
- SAP’s telco model: Telco Organization is a Party playing Service Provider; the subscriber is a Party playing Customer; they are linked by roles, not by stuffing customer fields onto the operator ([SAP](https://help.sap.com/docs/TELCO_ACCELERATOR/32f0086927f44c9ab1199f1dab8833cd/c28a207192be45be845984101d97d53f.html)).

**Recommendation.** Keep Syntropy `organizations` as the **Service Provider tenant** (the WISP). Do not put subscriber, agent, or site identity on that row. Do not rename it to `tenant` in the physical schema without a reviewed migration; the logical name can still be “company / operator.”

## 2. How WISP OSS products represent the operator

### 2.1 Splynx (single-ISP OSS, then partners)

Documented first-run configuration order ([Splynx basic configuration](https://deploy.splynx.com/basic-configuration/initial-steps/)):

1. **Company information** (`Config > Company Information`) — company details **and each partner’s details**, used in invoice / proforma / quote / receipt templates; partner commission and VAT; **company logo**.
2. **Tax rates** (`Config > Finance > Taxes`) — then set the rate on company information.
3. **Locations** — segmentation of customers, equipment, towers; reporting and client communication.
4. **Partners** — sub-providers with their own access, tariffs, customers, routers.
5. **Administrators** — employees and roles (not the company record).

Locations also carry tax/tax-group assignment; tax on a location is applied to invoices of customers in that location ([Splynx locations](https://wiki.splynx.com/administration/main/locations), [Splynx taxes](https://wiki.splynx.com/configuration/finance/taxes)). Invoice reports format money in the **system default currency**; per-customer currencies are not converted ([Splynx invoice report](http://docs.splynx.com/administration/reports/invoice_report)). QuickBooks sync uses an ISO 4217 currency code for the company documents ([Splynx QuickBooks](https://docs.splynx.com/addons_modules/quickbooks)).

### 2.2 Sonar (ISP BSS; multiple companies inside one instance)

- At least one **Company** is required before customers can be billed ([Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup)).
- Company fields used on invoices and payments: operating **Name**, phone, website, physical address, **Tax Identification**, **Checks Payable To** (legal payee, may differ from Name), logo, customer portal URL, remittance slip, ISP type (Avalara), billing-communications quiet hours.
- Companies **cannot be deleted, only disabled**. Existing accounts stay on a disabled company.
- Multiple companies are for **flanker brands** and **acquisitions**, each with its own customers, services, packages, logo, and portal URL ([Sonar multiple companies](https://docs.sonar.expert/companies/managing-multiple-companies-in-sonar-best-practices)).
- A Service belongs to **one company**. Payment processors may be associated **per company**, else the instance primary processor is used.
- Users and tickets are **not** company-scoped; staff with permission see all companies.
- Network Sites are POPs/towers/hardware locations, not companies ([Sonar network sites](https://sonarsoftware.helpjuice.com/en_US/networking/network-sites-overview)).
- Instance locale (timezone, currency format, date/time) is set at **instance setup**, separately from the company invoice identity ([Sonar company setup](https://docs.sonar.expert/companies/basic-company-setup)).

### 2.3 Powerlynx (multi-venue hotspot)

- **Location** = venue (hotel, café, office): name, optional **company name**, timezone, language, SSIDs, splash pages, plans, payment gateways ([Powerlynx locations](https://docs.powerlynx.app/system/locations.html), [FAQ](https://docs.powerlynx.app/faq.html)).
- **Hotspot** = NAS/controller talking RADIUS; Powerlynx does AAA, the venue’s ISP provides Internet ([Powerlynx hotspots](https://docs.powerlynx.app/system/hotspots.html)).
- New venue order: location (name, timezone, language) → hotspot → splash → plans → login options ([FAQ](https://docs.powerlynx.app/faq.html)).
- System-wide settings can be **overridden per location**.
- White-label: custom portal domain, logos, brand colors; each client venue has an independent branded portal under one operator account ([Powerlynx ISP](https://powerlynx.app/isp/)).

### 2.4 Comparison

| Concern | Splynx | Sonar | Powerlynx | Syntropy today |
|---|---|---|---|---|
| Operator legal/trading identity | Company Information + VAT + logo | Company (name vs payee, tax ID, address, logo, portal URL) | Location “company name” + splash brand | `organizations.name` only |
| Geographic ops | Locations (tax, customers, towers) | Network sites + serviceable addresses | Locations | `sites` |
| NAS | Routers under partner/location | Network devices | Hotspot under location | `routers` |
| Staff | Administrators | Users (instance-wide) | Operator users | `org_members` |
| Sub-brand / reseller | Partners | Extra companies | White-label locations / resellers | One org; agents are sales, not companies |
| Guest merchant | Company on invoices | Company on invoices | Location/company on portal | Printed org name; Paystack BYOK satellite |

**Not found (this review):** a public Azotel or Powercode **company-record field list** of the same depth as Sonar/Splynx. UISP documents UniFi **sites/hotspots**, not a WISP legal-entity model.

## 3. What must be fixed on the operator for operations

These are the attributes WISP/SaaS practice keeps **stable and explicit**. They do not all belong as columns on `organizations`; several belong on 1:1 profiles. They do need an authoritative home **per company**.

### 3.1 Identity and legal

| Attribute | Why operations need it | Source |
|---|---|---|
| Operating / trading name | Invoices, portal, vouchers, SMS | Sonar Name; Paystack trading name |
| Legal / payee name | Cheque/invoice remittance; MoR | Sonar Checks Payable To |
| Registered address | Invoices; NCC utility-bill / registered-address evidence | Sonar address; [NCC](https://ncc.gov.ng/frequently-asked-questions/what-are-requirements-obtaining-licence) |
| CAC RC / business-name number | Licence and KYC | NCC class/individual licence packs |
| Tax ID | Printed on invoices; tax authority | Sonar Tax Identification; Splynx VAT on company |
| Support phone, email, website | Invoices and portal | Sonar phone/website |
| Logo | Invoices and splash | Splynx, Sonar, Powerlynx |
| Customer portal URL | Emails and self-service | Sonar `CUSTOMER_PORTAL_URL` |

NCC **class licence** accepts Certificate of Incorporation **or** Registered Business Name, tax clearance, directors/proprietors, technical-staff certificates, brief of proposed service. **Individual licence** requires incorporation (not merely a business name), memorandum & articles, feasibility, registered-address form, utility bill, funding evidence ([NCC](https://ncc.gov.ng/frequently-asked-questions/what-are-requirements-obtaining-licence)). **Not found:** an NCC public statement that every café hotspot must hold an Individual ISP licence. Treat licence class as an operator fact to store, not as a Syntropy grant of spectrum.

NDPA: a data controller determines purposes and means of processing; data subjects have a right to be informed who the controller is ([NDPC](https://ndpc.gov.ng/)). Controllers/processors of major importance (including the **communication** sector, or >200 data subjects in six months) register with NDPC ([NDPC guidance notice PDF](https://ndpc.gov.ng/wp-content/uploads/2025/07/Updated-Guidance-Notice-on-Registtration-2024.pdf)). **Recommendation:** store controller display name, privacy contact, and privacy/terms URLs on the company (or a compliance profile), because guest capture of phone/MAC is processing of personal data.

### 3.2 Commercial / money

| Attribute | Why | Source |
|---|---|---|
| ISO 4217 currency | One functional currency for the company ledger | Splynx default currency / QuickBooks ISO code; Dynamics GP functional currency |
| Minor-unit money | Avoid float | Paystack amounts in kobo ([Paystack domain research already in-repo](./2026-08-03-syntropy-domain-research.md)); Syntropy ADR 0005 |
| Merchant keys | Guest pays the WISP | Paystack: keys identify **one** integration; each business has its own keys/webhooks ([auth](https://paystack.com/docs/api/authentication), [add business](https://support.paystack.com/en/articles/10643330)) |
| Statement / receipt brand | Card-network MoR consistency | [Stripe MoR](https://docs.stripe.com/connect/merchant-of-record) |
| Tax rates | Often **location**-scoped, defaulted from company | Splynx locations + taxes |

Stripe’s SaaS example: pet-groomer software — the **connected account** is MoR because it operates the storefront, is named at checkout, issues receipts, handles disputes ([Stripe](https://docs.stripe.com/connect/merchant-of-record)). That is the Syntropy hotspot case: the guest buys from the venue WISP.

Paystack **subaccounts** split settlement between a main account and another bank account; they are not a substitute for a separate merchant identity ([Paystack subaccounts](https://docs-v2.paystack.com/api/subaccount/), [transaction splits](https://support.paystack.com/en/articles/2132802-transaction-splits)). Paystack says add a **new business** when the legal entity, country, or compliance pack differs; keep one business when it is the same legal company and the same keys/payouts should apply ([add a business](https://support.paystack.com/en/articles/10643330)).

**Recommendation.** Keep ADR 0003 BYOK (`paystack_credentials` 1:1). Do not put secret keys on `organizations`. Do not route guest hotspot money through Syntropy’s platform Paystack account. Platform SaaS fees stay on `org_subscriptions`.

### 3.3 Locale and time

| Attribute | Why | Source |
|---|---|---|
| IANA timezone | Invoice periods, “valid till”, grace windows, quiet hours in local civil time | [IANA tz](https://data.iana.org/time-zones/tz-link.html); Powerlynx location timezone; Sonar instance locale; Syntropy `sites.timezone` already defaults `Africa/Lagos` |
| Locale / language | Portal and receipts | Powerlynx location language; Splynx portal languages |
| Currency format | Display only; storage stays integer minor units | Sonar instance currency format |

IANA: identify zones by region/city (`Africa/Lagos`), not by a numeric offset. Offsets and DST change by legislation ([IANA tz](https://data.iana.org/time-zones/tz-link.html), [RFC 6557](https://www.rfc-editor.org/info/rfc6557)).

**Recommendation.** Company default timezone `Africa/Lagos`; site may override. Persist all instants in UTC. Do not store `+1` or `WAT`.

### 3.4 Brand and guest-facing policy

| Attribute | Why | Source |
|---|---|---|
| Logo, colors, splash | Guest must recognize the seller | Sonar/Splynx/Powerlynx |
| Terms / privacy URLs | NDPA notice; captive terms | NDPC; Powerlynx municipal ToS |
| Support hours / SMS quiet hours | Billing communications delay | Sonar billing communications delay (max 12h) |
| Grace / voucher device policy | Already org-scoped in Syntropy | Current `grace_policy`, `voucher_device_policy` |

Powerlynx: branding and plans are **per location**, with system defaults. Sonar/Splynx: invoice brand is **per company**.

**Recommendation.** Company holds default guest brand (legal name, logo, support, terms). Site/router may override splash art. Voucher **issuer name** is the company operating name (already the Syntropy product rule).

### 3.5 Network isolation

RADIUS clients are identified per NAS (secret, NAS-Identifier / NAS-IP). That is a **router** fact, not a company display-name fact ([RFC 2865](https://www.rfc-editor.org/rfc/rfc2865.html)). Company-level RADIUS secret (Syntropy envelope on `organizations`) is a **tenant packet-auth** secret; per-router secrets belong on `routers`. Powerlynx stores RADIUS secret on the hotspot, not on the location name.

## 4. Multi-tenant SaaS: tenant vs workspace vs member

WorkOS documented rules ([Users and Organizations](https://workos.com/docs/authkit/users-organizations), [Organization API](https://workos.com/docs/reference/organization), [model B2B with organizations](https://workos.com/blog/model-your-b2b-saas-with-organizations)):

- Organization is a **top-level resource**. Connections, directories, and audit events belong to it. It usually represents **one customer company**.
- Users are identified by **email** (normalized lower-case). A user may be in zero, one, or many organizations via **memberships**.
- When a member leaves, **data remains with the organization**.
- Membership statuses: `pending`, `active`, `inactive` (soft-delete of seats).
- Granular roles live in **the application’s database**.
- Later WorkOS guidance: identity config (SSO) lives on the WorkOS organization; **workspaces** (product data) live in the app DB. Create a new tenant when the customer would set up a **separate SSO app**, own IT admin, own domain, or is billed separately ([multi-tenant B2B](https://workos.com/blog/multi-tenant-b2b-apps-workos-organizations)).

**Recommendation.** Syntropy already matches the B2B pattern: `users` global, `org_members` seats, tenant data keyed by `org_id`. Do not put members on `organizations`. Do not treat Authula as the tenant directory (Authula Organizations plugin is already rejected in-repo).

## 5. Immutable vs mutable after first sale

| Fact | Mutability in sources | Recommendation for Syntropy |
|---|---|---|
| `id` (tenant UUID) | Forever | Immutable |
| Functional currency | Dynamics GP: cannot change after posted transactions | Freeze after first posted payment/voucher/ledger row |
| Legal entity (CAC RC) | Paystack: different legal entity → new business | Changing RC means a **new company**, not an in-place edit |
| Merchant keys | Paystack: rotate; each business has its own | Rotatable envelopes; never share across orgs |
| Operating name / logo / phone | Sonar/Splynx editable; appears on future invoices | Mutable; snapshots already on vouchers/intents keep history |
| Legal payee name | Sonar Checks Payable To editable | Mutable with audit; do not rewrite old invoices |
| Timezone | Civil-time display; stored instants UTC | Mutable; changing it does not rewrite past UTC instants |
| `grace_policy`, voucher device policy | Operational knobs | Mutable; do not rewrite already-issued entitlements |
| `status` (active/suspended/deleted) | Sonar: disable, never delete company | Keep platform lifecycle; money rows survive purge |

## 6. What must never sit on the organization row

These are **other aggregates**. Putting them on `organizations` repeats the SID anti-pattern of hard-wiring roles into the party.

- Members and roles (`org_members`, `users`)
- Sites, routers, NAS secrets, portal slugs
- Packages, voucher inventory, redemptions, `max_redemptions` / `shared_users`
- Payment intents, entitlements, RADIUS usernames/passwords
- Platform SaaS subscription (`org_subscriptions`) and Paystack merchant envelopes (1:1 satellites)
- Guest/customer accounts
- Authula sessions

## 7. Gap versus Syntropy today

| Needed for operations | In Syntropy now | Gap |
|---|---|---|
| Tenancy UUID + display name + lifecycle | `organizations` | None |
| Seats / roles | `org_members` | None |
| Venue vs NAS | `sites` / `routers` | None |
| Guest merchant keys | `paystack_credentials` | None (keep BYOK) |
| Grace / voucher phone policy | columns on org | None |
| Trading vs legal name | single `name` | **Gap** |
| Address, phone, website, logo | not on org | **Gap** (logo exists on print as Syntropy mark) |
| CAC / tax / NCC licence | not on org; registration form has name/city/state only | **Gap** for KYC and invoices |
| Company timezone / currency | site timezone; money assumed NGN kobo | **Gap** if a second currency or TZ is ever needed — freeze NGN now |
| Terms/privacy URLs as org profile | platform env for public register | **Gap** on tenant guest portal |
| Controller identity (NDPA) | privacy page is platform-level | **Gap** per WISP |

`company_registrations` already captures applicant `company_name`, contact, phone, state, city, business type, expected sites/routers, consent. Those fields are **application** data and are scrubbed after approval; they are not copied onto `organizations` today (`000082_company_registrations`).

## 8. Recommended shape (not a migration)

Keep `organizations` as the **thin tenancy root**: id, operating name, status, lifecycle, operational JSON/policy columns that are truly company-scoped (grace, voucher device policy).

Add **1:1 profiles** (same pattern as `paystack_credentials` / `org_subscriptions`), rather than widening the root with every new fact:

| Profile | Owns |
|---|---|
| **Legal / compliance** | legal_name, cac_rc, tax_id, registered_address, ncc_licence_class/number, ndpa controller contact, terms_url, privacy_url |
| **Brand / guest** | logo, support_phone, support_email, website, default splash theme, timezone, locale |
| **Money** | currency=`NGN` (frozen), Paystack envelopes (already), statement descriptor |
| **Network** | org RADIUS envelope (already), `org_network_profiles` (already) |

**Do not** model a second WISP brand as a site. Sonar/Splynx use a **company/partner** when invoice brand, tax, and merchant differ. Use a **site** when it is the same company at another venue.

**Do not** implement this in the same change as a RADIUS rewrite, signup enablement, or live-org suspend.

## 9. Sources

- TM Forum SID: https://web.tmforum.org/oda/information-systems/information-framework-sid
- TM Forum Figure C.01: https://www.tmforum.org/MODA/EARoot/EA4/EA2/EA3/EA1/EA1053.htm
- TM Forum ServiceProvider role: https://www.tmforum.org/MODA/EARoot/EA4/EA2/EA10/EA1/EA6116.htm
- SAP Party Management: https://help.sap.com/docs/TELCO_ACCELERATOR/32f0086927f44c9ab1199f1dab8833cd/c28a207192be45be845984101d97d53f.html
- Splynx initial config: https://deploy.splynx.com/basic-configuration/initial-steps/
- Splynx locations: https://wiki.splynx.com/administration/main/locations
- Splynx taxes: https://wiki.splynx.com/configuration/finance/taxes
- Sonar company setup: https://docs.sonar.expert/companies/basic-company-setup
- Sonar multiple companies: https://docs.sonar.expert/companies/managing-multiple-companies-in-sonar-best-practices
- Powerlynx locations: https://docs.powerlynx.app/system/locations.html
- Powerlynx FAQ: https://docs.powerlynx.app/faq.html
- Powerlynx hotspots: https://docs.powerlynx.app/system/hotspots.html
- WorkOS orgs: https://workos.com/docs/authkit/users-organizations
- Stripe MoR: https://docs.stripe.com/connect/merchant-of-record
- Paystack auth: https://paystack.com/docs/api/authentication
- Paystack add business: https://support.paystack.com/en/articles/10643330
- IANA tz: https://data.iana.org/time-zones/tz-link.html
- NCC licences: https://ncc.gov.ng/frequently-asked-questions/what-are-requirements-obtaining-licence
- NDPC: https://ndpc.gov.ng/
- Microsoft Dynamics GP functional currency: https://learn.microsoft.com/en-us/troubleshoot/dynamics/gp/set-up-a-company-management (mirrored at the SupportArticles GitHub path cited above)
