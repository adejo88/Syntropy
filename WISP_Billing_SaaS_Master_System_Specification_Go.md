# Complete WISP Billing SaaS System Specification

> **Architecture baseline updated 28 November 2026:** Go modular monolith backend; Authula for identity/authentication and RBAC foundation; PostgreSQL; Ent ORM with sqlc for complex SQL; pgx; tenant-aware authorization and PostgreSQL RLS defense-in-depth. Frontend technology is still open. Components marked “recommended” or “pending POC” are not yet implementation-validated.

## Architecture Decision Summary

| Area | Decision / direction | Status |
|---|---|---|
| Backend language | Go | Selected |
| Backend architecture | Modular monolith; separate network/worker services where operationally useful | Selected |
| Identity and authentication | Authula | Candidate selected for POC; validate APIs, security, tenancy and maintenance |
| RBAC | Authula RBAC primitives plus Go tenant-aware authorization enforcement and business policy | Direction selected; integration details to validate |
| Database | PostgreSQL | Selected |
| ORM | Ent (entgo) | Selected for POC |
| Complex query/data access | sqlc with explicit SQL | Selected for POC |
| PostgreSQL driver | pgx | Selected |
| Schema migrations | Ent/Atlas versioned migrations | Recommended; validate workflow |
| Multi-tenancy | Shared database/shared schema with tenant context and tenant IDs; PostgreSQL RLS for defense-in-depth | Selected direction |
| HTTP router | Chi on `net/http` | Recommended |
| Background jobs | Redis + Asynq | Recommended; validate queue and scheduling needs |
| API | REST with OpenAPI | Selected direction |
| Deployment | Docker on Ubuntu, Nginx reverse proxy | Selected direction |
| Frontend | Web frontend framework not selected | Open decision |
| Network authentication | RADIUS, with FreeRADIUS considered as initial service | Direction; architecture POC |

The stack selections are a working baseline for the system specification, not a claim that each dependency has already been integrated or tested. Validate Authula integration, Ent/sqlc transaction interoperability, RLS behavior with pooled connections, migration workflow, queue behavior and network-service separation in technical spikes before production commitment.

## 1. Product Vision

The system will be a **multi-tenant, cloud-based WISP and WiFi ISP management SaaS platform** that allows network operators to manage their internet businesses from a single platform.

The platform will serve businesses ranging from small WiFi hotspot operators with one MikroTik router to large ISPs operating multiple locations, routers, access points, and thousands of subscribers.

The platform provides:

- ISP/WISP business management
- Subscriber/customer management
- Internet service and package management
- Hotspot voucher management
- PPPoE subscriber management
- MikroTik router management
- RADIUS authentication and accounting
- Automated subscription billing
- Payment collection
- Customer portals
- Network monitoring
- Staff management and RBAC
- Multi-location management
- SaaS subscription management for the platform owner
- Tenant onboarding and automated provisioning

The system will be offered as a SaaS product where operators register, create their own workspace, connect their network, configure services, and operate independently without requiring manual intervention by the platform administrator.

---

## 2. System Structure

The system consists of three primary applications:

1. **SaaS Platform Administration** — platform owner, tenants, plans, subscriptions, billing, support, system monitoring.
2. **WISP Operator Management Portal** — network owner, staff, locations, routers, customers, packages, vouchers, payments, reports.
3. **Subscriber Portal** — internet customers, buy packages, pay, activate vouchers, manage accounts, usage, renew.

The applications interact with network infrastructure such as MikroTik, RADIUS, Hotspot, PPPoE, DHCP, APs, and network connectors.

---

## 3. User Types and Access Control

### 3.1 Platform-level users

| Role | Responsibility |
|---|---|
| SaaS Super Administrator | Complete platform control |
| Platform Operations | Tenant provisioning, infrastructure and operational management |
| SaaS Billing Administrator | SaaS plans, invoices, subscriptions and payment reconciliation |
| Customer Success | Tenant onboarding and assistance |
| Support Agent | Support tickets, diagnostics and authorized tenant assistance |
| Platform Auditor | Read-only audit trails, financial records and administrative actions |

Platform users operate across tenants under platform-level permissions.

### 3.2 Tenant-level users

| Role | Responsibility |
|---|---|
| Tenant Owner | Business owner and subscription management |
| Tenant Administrator | Full tenant management |
| Network Administrator | Routers, RADIUS, APs and network configuration |
| Billing Officer | Billing, payments, reconciliation and reports |
| Sales Officer | Customer registration, voucher sales and subscriptions |
| Support Agent | Subscriber support and account assistance |
| Location Manager | Management of assigned locations |
| Voucher Agent | Voucher creation and sales |
| Read-only User | Reports and records without modification privileges |

### 3.3 Subscriber/customer users

The WISP's subscribers can:

- Register or log in
- View their internet subscription
- Buy packages
- Pay invoices
- Redeem vouchers
- View usage
- Renew subscriptions
- View payment history
- Manage connected devices, where supported
- Report issues
- Request support

---

## 4. SaaS Registration and Tenant Onboarding

The platform should use a self-service onboarding workflow, with optional assisted onboarding for larger operators.

### 4.1 Registration

The prospective WISP operator registers using:

- Full name
- Business name
- Email address
- Phone number
- Country
- State/region
- Password
- Business type
- Approximate number of subscribers
- Existing network equipment
- Referral code (optional)

The registration process should be simple and should not require the user to configure their network before creating an account.

### 4.2 Verification

After registration:

1. Verify email.
2. Verify phone number using OTP.
3. Accept terms of service and privacy policy.
4. Create the user account.
5. Create tenant workspace.
6. Assign the user Tenant Owner role.
7. Provision tenant resources.
8. Start trial subscription.
9. Redirect to onboarding dashboard.

### 4.3 Tenant Workspace Provisioning

Each tenant receives:

- Unique Tenant ID
- Unique workspace name
- Workspace slug
- Business profile
- Currency
- Country
- Timezone
- Default administrator
- Tenant roles
- Default settings
- Subscription record
- Trial entitlement
- Tenant-level audit trail
- Customer portal configuration
- Default billing configuration

Example:

```text
Tenant
 ├── ID: TEN-000104
 ├── Business: Syntropy WiFi
 ├── Slug: syntropy-wifi
 ├── Country: Nigeria
 ├── Currency: NGN
 ├── Timezone: Africa/Lagos
 ├── Owner: Business Owner
 ├── Subscription: Trial
 └── Status: Active
```

---

## 5. SaaS Subscription, Pricing and Plan Management

The platform owner controls the SaaS commercial model from the platform administration portal.

### 5.1 Subscription Plans

Initial commercial plans:

| Feature | Starter | Growth | Business | Enterprise |
|---|---:|---:|---:|---:|
| Monthly fee | ₦5,000 | ₦15,000 | ₦35,000 | Custom |
| Subscribers | 100 | 500 | 2,000 | Custom |
| Locations | 1 | 5 | 20 | Custom |
| Routers | 1 | 5 | 20 | Custom |
| Staff accounts | 2 | 5 | 15 | Custom |
| Hotspot | Yes | Yes | Yes | Yes |
| Voucher management | Yes | Yes | Yes | Yes |
| PPPoE | Basic | Yes | Yes | Yes |
| RADIUS | Optional/basic | Yes | Yes | Yes |
| Payment integrations | Basic | Yes | Yes | Yes |
| Customer portal | Yes | Yes | Yes | Yes |
| Reports | Basic | Advanced | Advanced | Advanced |
| API access | No | Limited | Yes | Yes |
| Custom domain | Add-on | Add-on | Included | Included |
| Priority support | No | No | Optional | Included/contract |

Plan configuration must be editable by authorized platform administrators without requiring a software deployment.

### 5.2 Billing Models

The platform should support:

- Fixed monthly subscription
- Fixed annual subscription
- Subscriber-based billing
- Tiered subscriber pricing
- Minimum subscription fees
- Custom negotiated subscriptions
- Trial subscriptions
- Discounted promotional subscriptions
- Add-on subscriptions

### 5.3 Subscriber-based Pricing Engine

The billing engine must calculate charges based on configurable subscriber-count rules.

Example:

| Subscriber range | Rate |
|---|---:|
| 1–1,000 | $0.55 |
| 1,001–5,000 | $0.44 |
| 5,001–10,000 | $0.33 |
| Above 10,000 | $0.165 |

The system must support:

- Graduated pricing
- Flat pricing by subscriber tier
- Minimum monthly fee
- Maximum subscriber limits
- Included subscribers
- Additional subscriber charges
- Monthly subscriber snapshots
- Pricing changes with effective dates
- Proration (configurable)
- Annual billing discounts

#### Billable Subscriber Definition

A configurable billable subscriber definition should determine which customers count toward SaaS subscription charges.

Recommended default:

- Active subscriber: counts
- Suspended subscriber: does not count
- Inactive subscriber: does not count
- Archived subscriber: does not count
- Trial subscriber: configurable
- Multiple services for the same subscriber: count once by default

The SaaS billing engine should calculate billable subscriber counts at the tenant level, not the tenant's own internet billing records.

### 5.4 Trial Management

Default trial:

- 14 days
- No credit card required
- Full core functionality
- Limited maximum subscriber count
- Trial extension by authorized support
- One trial per verified business by default, subject to abuse controls

Trial lifecycle:

```text
Registration
    ↓
Provision Workspace
    ↓
Trial Started
    ↓
Trial Active
    ↓
Trial Expiry Notification
    ↓
Trial Expired
    ↓
Grace Period
    ↓
Subscription Payment
    ↓
Paid Subscription
```

The platform must send notifications at configurable intervals before trial expiry, such as:

- 7 days before expiry
- 3 days before expiry
- 1 day before expiry
- On expiry
- During grace period

### 5.5 Subscription Lifecycle

Statuses:

```text
Pending
Trial
Active
PastDue
GracePeriod
Suspended
Cancelled
Expired
```

Rules:

- Payment success activates or renews the subscription.
- Payment failure changes the subscription to PastDue.
- PastDue may enter a configured grace period.
- Grace period expiration restricts tenant operations.
- Suspended tenants cannot execute network provisioning commands.
- The tenant owner retains access to subscription, payment, and data export functions.
- Cancellation does not immediately delete tenant data.
- Tenant data is retained according to the platform retention policy.
- Reactivation restores access subject to account and network reconciliation.

---

## 6. Tenant Business Profile and Configuration

Each WISP must have its own business configuration.

### 6.1 Business Profile

- Business name
- Trading name
- Legal business name
- Logo
- Contact email
- Contact phone
- Address
- Country
- State
- City
- Currency
- Timezone
- Tax registration (optional)
- Website
- Customer support contact
- Invoice numbering format
- Receipt numbering format
- Terms and conditions

### 6.2 Branding

Each tenant can customize:

- Logo
- Brand colors
- Portal title
- Login page
- Voucher design
- Invoice design
- Receipt design
- Email templates
- SMS sender name, where supported
- Customer portal domain
- Portal footer
- Support contact details

Custom domains should be available as an add-on or included in higher-tier subscriptions.

---

## 7. Network and Infrastructure Management

The network module manages the physical and logical infrastructure of each WISP.

### 7.1 Network Locations

A tenant can manage multiple locations, such as:

- Main office
- Campus
- Hotel
- Estate
- Shopping complex
- Community network
- Branch
- Outdoor hotspot

Each location contains:

- Location name
- Address
- GPS coordinates (optional)
- Timezone
- Network description
- Router list
- AP list
- Customer assignments
- Package availability
- Location manager
- Status

### 7.2 Routers

Supported initial router type: **MikroTik RouterOS**.

Router records include:

- Router name
- Router identity
- Router model
- RouterOS version
- Location
- Management IP
- Connection method
- API port
- API username
- Credentials stored encrypted
- Connector ID, where applicable
- Router status
- Last successful connection
- Last synchronization
- CPU
- Memory
- Uptime
- Configuration synchronization status

#### Router Connection Methods

1. Direct API connection
2. Secure cloud connector
3. RADIUS integration
4. Manual configuration mode

#### Router Actions

Authorized users can:

- Test connection
- Synchronize configuration
- View router status
- View active sessions
- Manage Hotspot users
- Manage PPPoE users
- Create profiles
- Create queues
- Suspend users
- Re-enable users
- Disconnect sessions
- View router logs, where supported
- View synchronization errors

Router actions must be recorded in an audit log.

### 7.3 Access Points

AP management supports compatible access points, including MikroTik, Grandstream, TP-Link, Ubiquiti and other supported equipment.

Access point records include:

- AP name
- MAC address
- Manufacturer
- Model
- Location
- SSID
- Management IP
- Network/router association
- VLAN
- Status
- Last seen
- Connected client count, if integration supports it

The initial version should not promise universal AP management. It should support network association and basic monitoring, then expand integrations based on hardware APIs.

### 7.4 Network Monitoring

The network dashboard displays:

- Router online/offline status
- AP online/offline status
- Active subscriber sessions
- Active Hotspot users
- Active PPPoE users
- CPU and memory utilization
- WAN status
- Latency
- Packet loss
- Data traffic
- Connection uptime
- Last communication time
- Synchronization errors

Alerts:

- Router offline
- Router connection failure
- High CPU
- High memory
- High packet loss
- WAN failure
- RADIUS failure
- Connector offline
- Unusual session volume

Alert channels:

- In-app notifications
- Email
- SMS
- WhatsApp integration, where supported

---

## 8. Internet Service and Package Management

This module defines what the WISP sells to subscribers.

### 8.1 Service Types

1. Hotspot vouchers
2. Hotspot accounts
3. PPPoE subscriptions
4. DHCP-managed subscriptions
5. Fixed wireless subscriptions
6. Prepaid internet
7. Postpaid internet
8. Recurring subscriptions
9. One-time service packages

### 8.2 Internet Package Definition

Each package includes:

- Package name
- Package code
- Service type
- Price
- Currency
- Duration
- Bandwidth download
- Bandwidth upload
- Data quota
- Data quota unit
- Validity period
- Expiry rule
- Number of devices
- Session limit
- Location availability
- Router/profile association
- Package status
- Sales channel
- Tax configuration
- Description

Example:

| Package | Price | Duration | Download | Upload |
|---|---:|---|---:|---:|
| 1 Hour | ₦300 | 1 Hour | 5 Mbps | 2 Mbps |
| 3 Hours | ₦500 | 3 Hours | 5 Mbps | 2 Mbps |
| Daily | ₦1,000 | 24 Hours | 10 Mbps | 5 Mbps |
| Weekly | ₦3,500 | 7 Days | 10 Mbps | 5 Mbps |
| Monthly | ₦15,000 | 30 Days | 20 Mbps | 10 Mbps |

These are sample packages, not fixed platform defaults.

### 8.3 Package Activation Rules

Configurable activation triggers:

- First login
- First successful authentication
- Voucher redemption
- Payment confirmation
- Manual activation
- Scheduled activation

Package expiration rules:

- Fixed calendar expiry
- Duration from purchase
- Duration from first login
- End of billing cycle
- Manual expiry

### 8.4 Package Availability

Packages can be:

- Global across the tenant
- Limited to specific locations
- Limited to specific routers
- Limited to specific SSIDs
- Limited to specific customer categories
- Available only through vouchers
- Available only through the customer portal
- Available to authorized sales staff

---

## 9. Subscriber Management (CRM)

The subscriber module is the central customer record of each WISP.

### 9.1 Subscriber Registration

Subscribers can be registered through:

- Tenant staff
- Self-service portal
- Voucher redemption
- Hotspot login/signup
- API
- Bulk import

### 9.2 Subscriber Record

| Field | Description |
|---|---|
| Subscriber ID | Unique internal ID |
| Customer number | Tenant-specific sequential/reference number |
| Full name | Subscriber's name |
| Phone number | Primary contact |
| Email | Optional email |
| Address | Service address |
| Location | Assigned network location |
| Customer type | Individual, business, organization |
| Status | Active, inactive, suspended, archived |
| Registration date | Account creation date |
| Registration source | Portal, staff, voucher, import |
| Notes | Customer notes |
| Tags | Custom classifications |

### 9.3 Subscriber Account

A subscriber may have one or more internet services:

```text
Subscriber
    ├── Profile
    ├── Contacts
    ├── Service Addresses
    ├── Internet Services
    │     ├── Hotspot
    │     ├── PPPoE
    │     └── Fixed Wireless
    ├── Invoices
    ├── Payments
    ├── Vouchers
    ├── Sessions
    ├── Usage
    ├── Support Tickets
    └── Audit History
```

### 9.4 Subscriber Statuses

- Prospect
- Active
- Suspended
- Inactive
- Expired
- Archived

Status transitions must be controlled by business rules.

Example:

```text
Prospect → Active
Active → Suspended
Suspended → Active
Active → Inactive
Inactive → Active
Any permitted status → Archived
```

### 9.5 Subscriber Operations

Staff can:

- Create subscribers
- Edit subscriber details
- Assign packages
- Renew subscriptions
- Suspend services
- Reactivate services
- Change packages
- View payment history
- View active sessions
- Disconnect sessions
- Generate vouchers
- Create invoices
- Record payments
- View usage
- Add notes
- Export subscriber information

### 9.6 Bulk Import

The platform supports CSV/Excel import.

Importable fields:

- Name
- Phone
- Email
- Customer ID
- Service type
- Package
- Router
- Location
- Username
- Account status
- Expiry date
- Balance, where permitted

Import workflow:

1. Upload file
2. Select import template
3. Map columns
4. Validate
5. Display errors
6. Preview records
7. Confirm import
8. Create subscribers
9. Create services
10. Generate import report

Duplicate detection should use tenant-configurable criteria such as phone number, email, customer number, and username.

---

## 10. Hotspot Voucher Management

Voucher management is a core module and must be designed as a first-class feature.

### 10.1 Voucher Generation

The operator can generate voucher batches.

Batch configuration:

- Batch name
- Package
- Location
- Router
- Quantity
- Voucher username format
- Password format
- Random code length
- Prefix
- Username/password mode
- Expiry
- Selling price
- Cost (optional)
- Sales agent
- Remarks

### 10.2 Voucher Authentication Modes

- Username and password
- Username only
- PIN
- QR code
- Printed voucher
- Mobile portal redemption

### 10.3 Voucher Statuses

```text
Generated
Available
Sold
Redeemed
Active
Expired
Revoked
```

The system must distinguish between voucher inventory, voucher sale, voucher redemption, and an active internet session.

### 10.4 Voucher Lifecycle

```mermaid
flowchart TD
    A[Create Voucher Batch] --> B[Generate Vouchers]
    B --> C[Available Inventory]
    C --> D[Voucher Sold]
    D --> E[Payment Confirmed]
    E --> F[Voucher Redeemed]
    F --> G[Internet Service Activated]
    G --> H[Active Session]
    H --> I[Package Expired]
```

Voucher sales should be recorded separately from voucher activation. A voucher may be sold today but redeemed later.

### 10.5 Voucher Distribution

Vouchers can be:

- Printed
- Exported to PDF
- Exported to CSV
- Displayed as QR codes
- Sent by SMS
- Sent by email
- Sold from a portal
- Sold by a tenant sales agent
- Sold through API integrations

### 10.6 Voucher Inventory

The system tracks:

- Generated count
- Available count
- Sold count
- Redeemed count
- Expired count
- Revoked count
- Sales value
- Cost
- Profit
- Remaining inventory

### 10.7 Sales Agents

Each tenant can create sales agents.

Agent features:

- Agent profile
- Assigned location
- Voucher inventory allocation
- Voucher sales
- Sales commission
- Daily sales
- Outstanding balance
- Agent account statement
- Settlement
- Agent performance

The sales-agent module should be configurable and not required for all operators.

---

## 11. Billing and Invoicing for ISP Subscribers

The billing module is the financial engine of the WISP and supports prepaid and postpaid models.

### 11.1 Billing Types

#### Prepaid

The customer pays before receiving internet access:

- Voucher payment
- Package purchase
- Subscription renewal
- Wallet payment
- Manual payment
- Payment gateway

#### Postpaid

The customer receives internet service and is billed periodically:

- Monthly invoices
- Usage charges
- Recurring service fees
- Additional charges
- Discounts
- Taxes
- Late fees, if configured

### 11.2 Invoice Management

Each invoice includes:

- Invoice number
- Subscriber
- Invoice date
- Due date
- Billing period
- Service items
- Quantity
- Unit price
- Discount
- Tax
- Total
- Amount paid
- Outstanding balance
- Status

Invoice statuses:

```text
Draft
Issued
PartiallyPaid
Paid
Overdue
Cancelled
```

### 11.3 Automatic Billing

The billing scheduler must:

1. Identify subscriptions due for billing.
2. Generate invoices.
3. Apply configured discounts.
4. Apply taxes.
5. Attempt automatic payment, if enabled.
6. Record payment results.
7. Activate, renew or suspend services according to rules.
8. Notify subscribers.
9. Generate failed-payment tasks.
10. Update the account balance.

### 11.4 Billing Configuration

Each tenant can configure:

- Billing cycle
- Billing date
- Invoice generation
- Invoice numbering
- Payment due date
- Grace period
- Suspension rules
- Late fees
- Tax rates
- Discounts
- Auto-renewal
- Proration
- Service activation rules
- Service renewal rules

---

## 12. Payment Management and Reconciliation

The platform supports multiple payment channels.

### 12.1 Payment Channels

- Card payments
- Bank transfers
- USSD, where available
- Payment gateway
- Manual bank payment recording
- Cash payments
- POS
- Voucher payments
- Wallet payments

### 12.2 Payment Gateway Integrations

For Nigeria, the system should support a payment abstraction layer for:

- Paystack
- Flutterwave
- Monnify
- Other supported providers

Gateway integration should be tenant-configurable based on the commercial model.

The platform can either:

1. Use platform-managed payment gateways, with transactions routed through the platform's merchant account and reconciled to tenant accounts, or
2. Allow each tenant to connect their own merchant account.

**Long-term recommendation:** tenant-owned merchant accounts wherever practical. This reduces the SaaS platform's responsibility for holding and distributing customer funds, simplifies settlement ownership, and allows operators to receive money directly.

### 12.3 Payment Record

Each payment includes:

- Payment ID
- Tenant
- Subscriber
- Invoice
- Amount
- Currency
- Payment method
- Gateway
- Gateway transaction reference
- Payment date
- Payment status
- Settlement status
- Transaction fee
- Net amount
- Reconciliation status

### 12.4 Payment Statuses

```text
Initiated
Pending
Successful
Failed
Reversed
Refunded
PartiallyRefunded
```

### 12.5 Reconciliation

The platform provides:

- Gateway transaction matching
- Invoice matching
- Duplicate transaction detection
- Unmatched transaction reports
- Payment reversals
- Refunds
- Settlement reports
- Daily reconciliation

Financial records must never be deleted to correct errors. Corrections must be performed using reversal, adjustment, refund or other traceable transactions.

---

## 13. Wallet and Prepaid Balance Management

Wallets are optional and can be enabled per tenant.

A subscriber can deposit funds into their wallet and use those funds for:

- Package purchases
- Subscription renewal
- Voucher purchases
- Recurring billing
- Additional services

### Wallet Operations

- Deposit
- Debit
- Refund
- Adjustment
- Transfer, if enabled
- Transaction history
- Balance inquiry

Wallet balances must be derived from a transaction ledger, not updated without an associated financial record.

Example:

| Transaction | Amount | Balance |
|---|---:|---:|
| Deposit | +₦10,000 | ₦10,000 |
| Monthly package | −₦5,000 | ₦5,000 |
| Voucher | −₦1,000 | ₦4,000 |
| Refund | +₦1,000 | ₦5,000 |

Wallet transactions must be immutable and auditable.

---

## 14. PPPoE Subscriber Management

For WISPs that use PPPoE, the system provides a dedicated management module.

### 14.1 PPPoE Account

- Username
- Password or credential management
- Subscriber
- Router
- Service profile
- IP address
- MAC address, where applicable
- Package
- Status
- Expiry
- Billing type
- Session limit

### 14.2 PPP Profiles

The operator can configure:

- Profile name
- Download speed
- Upload speed
- Burst speed
- Burst threshold
- Burst duration
- IP pool
- Session timeout
- Idle timeout
- Service expiry
- Data quota
- Number of simultaneous sessions

### 14.3 PPPoE Operations

- Create account
- Change password
- Change profile
- Assign static IP
- Suspend
- Reactivate
- Disconnect
- View sessions
- View usage
- Renew
- Expire automatically

---

## 15. RADIUS Authentication and Accounting

The platform offers hosted RADIUS as an integrated network service.

RADIUS provides centralized authentication, authorization and accounting for supported network equipment.

### 15.1 RADIUS Functions

- User authentication
- Service authorization
- Bandwidth attributes
- Session limits
- IP assignment
- Accounting start
- Accounting stop
- Interim accounting
- Session tracking
- Disconnect requests
- Change of Authorization (CoA)
- Access policy enforcement

### 15.2 RADIUS-supported Services

- Hotspot
- PPPoE
- Supported wireless access networks
- Compatible enterprise authentication deployments, where supported

### 15.3 RADIUS User Attributes

The platform assigns relevant attributes based on subscriber packages.

Examples:

- `Mikrotik-Rate-Limit`
- `Session-Timeout`
- `Idle-Timeout`
- `Framed-IP-Address`
- `Framed-Pool`
- `Simultaneous-Use`
- `Calling-Station-Id`
- `NAS-Identifier`

Attributes depend on equipment and service configuration.

### 15.4 Session Management

The platform displays:

- Subscriber
- Username
- Router/NAS
- IP address
- MAC address
- Session start
- Session duration
- Upload
- Download
- Package
- Status

The system supports disconnecting sessions where the integration allows it.

---

## 16. Subscriber Self-Service Portal

Each tenant receives a customer-facing portal where subscribers interact with their ISP.

### 16.1 Portal Features

Subscribers can:

- Register
- Login
- View account information
- Buy internet packages
- Renew packages
- Purchase vouchers
- Redeem vouchers
- Pay invoices
- View payment history
- View active subscriptions
- View usage
- View connected sessions
- Change passwords
- Manage permitted devices
- View notifications
- Contact support
- Report service issues

### 16.2 Portal Authentication

Support:

- Username/password
- Phone number
- OTP
- Voucher authentication
- QR-based access
- Captive portal integration

### 16.3 Captive Portal

The captive portal supports:

- Tenant branding
- Login
- Voucher redemption
- Package selection
- Payment
- Registration
- Terms and conditions
- Network-specific redirect
- Return to original destination
- Authentication status

---

## 17. Tenant Staff and Workforce Management

Each tenant manages its own staff.

### 17.1 Staff Management

- Invite staff
- Assign roles
- Assign locations
- Set permissions
- Disable accounts
- Reset passwords
- Configure MFA
- Review login history
- Review audit logs

### 17.2 Permissions

Permissions should be granular.

Examples:

```text
Subscribers.View
Subscribers.Create
Subscribers.Edit
Subscribers.Suspend

Billing.View
Billing.CreateInvoice
Billing.RecordPayment
Billing.Refund

Vouchers.View
Vouchers.Generate
Vouchers.Sell
Vouchers.Revoke

Network.View
Network.ManageRouters
Network.ManageProfiles
Network.DisconnectSessions

Reports.View
Reports.Export

Tenant.Settings
Tenant.Users
Tenant.Subscription
```

Roles should be configurable within tenant limits.

### 17.3 Location-based Permissions

Staff may be restricted to particular locations.

For example:

- Location Manager A → Location 1
- Location Manager B → Location 2
- Billing Officer → All locations
- Network Administrator → All routers

Restrictions must apply to queries, reports, exports, and actions—not only menu visibility.

---

## 18. Notifications and Communication

The platform includes a notification engine.

### 18.1 Channels

- In-app
- Email
- SMS
- WhatsApp, where supported
- Push notifications, where supported

### 18.2 Subscriber Notifications

- Account registration
- Package activation
- Payment receipt
- Invoice issued
- Invoice due
- Payment overdue
- Subscription expiry
- Service suspended
- Service restored
- Voucher purchased
- Voucher redeemed
- Password change
- Support ticket updates

### 18.3 Tenant Notifications

- Router offline
- AP offline
- RADIUS failure
- Payment gateway failure
- SaaS subscription renewal
- Trial expiry
- SaaS invoice
- Subscription payment failed
- Tenant limit reached
- Security alerts

### 18.4 Notification Templates

Tenants can customize permitted templates with variables.

Example:

```text
Hello {{subscriber.name}},

Your {{package.name}} internet package
has been activated successfully.

Expiry: {{service.expiry_date}}

Thank you for choosing {{tenant.business_name}}.
```

---

## 19. Support and Ticket Management

Each tenant can manage support requests from subscribers and submit support requests to the SaaS provider.

### 19.1 Subscriber Tickets

Fields:

- Ticket number
- Subscriber
- Subject
- Description
- Category
- Priority
- Status
- Assigned staff
- Location
- Attachments
- Created date
- Resolved date

Statuses:

```text
Open
InProgress
WaitingForCustomer
Resolved
Closed
```

### 19.2 Tenant-to-Platform Support

Tenants can submit tickets for:

- Router integration problems
- Billing questions
- Network setup assistance
- Account problems
- Data migration
- Subscription issues
- Feature requests

Platform support access must be authorized, time-limited, logged, restricted to scope and revocable.

---

## 20. Reporting and Analytics

Each tenant receives a business analytics dashboard.

### 20.1 Dashboard

- Total subscribers
- Active subscribers
- Suspended subscribers
- New subscribers
- Active Hotspot users
- Active PPPoE users
- Active sessions
- Revenue today
- Revenue this month
- Outstanding invoices
- Voucher sales
- Voucher inventory
- Router online status
- AP online status
- Network utilization
- Payment success rate

### 20.2 Financial Reports

- Revenue report
- Daily collection
- Monthly collection
- Payment method analysis
- Outstanding balance
- Invoice aging
- Refunds
- Discounts
- Tax report
- Wallet balances
- Voucher sales
- Agent sales
- Sales commissions
- Profitability reports

### 20.3 Subscriber Reports

- Subscriber list
- Subscriber growth
- Active subscribers
- Suspended subscribers
- Expiring subscriptions
- New subscribers
- Subscriber churn
- Location analysis
- Package analysis

### 20.4 Network Reports

- Active sessions
- Session history
- Data usage
- Router availability
- AP availability
- Bandwidth utilization
- Authentication failures
- RADIUS logs
- Disconnect history

Reports should support:

- Date filtering
- Location filtering
- Package filtering
- CSV export
- Excel export
- PDF export
- Scheduled reports (later phase)

---

## 21. SaaS Platform Administration

This is the control panel for the company operating the SaaS, separate from tenant management.

### 21.1 Platform Dashboard

Display:

- Total tenants
- Active subscriptions
- MRR
- Trials
- Churn
- Past-due subscriptions
- New registrations
- Subscriber totals across tenants
- Platform health

Illustrative dashboard values must not be mistaken for actual business metrics.

### 21.2 Tenant Management

Platform administrators can:

- View all tenants
- Search tenants
- Create tenant manually
- View tenant profile
- View tenant subscription
- View usage
- View active subscribers
- View locations
- View routers
- View tenant health
- Extend trial
- Change plan
- Apply discount
- Suspend tenant
- Reactivate tenant
- Cancel subscription
- Initiate authorized support access
- View tenant audit history
- Manage retention and deletion requests

### 21.3 Tenant Details Page

```text
Tenant Overview
 ├── Business Profile
 ├── Owner
 ├── Tenant Status
 ├── Created Date
 ├── Subscription
 ├── Plan
 ├── Billing
 ├── Subscriber Count
 ├── Locations
 ├── Routers
 ├── Usage
 ├── Payments
 ├── Support Tickets
 ├── Onboarding Progress
 ├── Security Events
 └── Audit Logs
```

### 21.4 SaaS Plan Administration

Platform administrators can:

- Create plans
- Edit plans
- Retire plans
- Define pricing
- Define subscriber limits
- Define router limits
- Define location limits
- Define staff limits
- Define features
- Define add-ons
- Define billing cycles
- Define trial rules
- Define discounts
- Define enterprise contracts

Plan changes should support effective dates to prevent retroactive billing changes from corrupting previous invoices.

### 21.5 SaaS Billing Administration

The platform maintains its own billing records:

- SaaS invoices
- Subscription charges
- Payments
- Payment failures
- Discounts
- Credits
- Refunds
- Taxes
- Outstanding balances
- Revenue reports
- Reconciliation

SaaS billing ledger must be independent of the WISP tenant's subscriber billing ledger.

### 21.6 SaaS Customer Success

Customer Success users should see onboarding progress:

| Onboarding milestone | Status |
|---|---|
| Account registered | Completed |
| Email verified | Completed |
| Workspace created | Completed |
| Business profile | Completed |
| Router connected | Pending |
| Package created | Pending |
| Payment configured | Pending |
| First voucher created | Pending |
| First subscriber activated | Pending |
| Paid subscription | Pending |

This enables Customer Success to identify customers who are stuck and proactively assist them.

---

## 22. Technical Architecture

The system should be designed as a modular SaaS application with a central control plane, tenant business application, network services, payment integrations, and customer-facing portals.

### 22.1 Recommended Technology Stack

- **Backend language:** Go
- **Backend architecture:** Modular monolith with well-defined internal modules and service boundaries
- **HTTP/API framework:** Chi router (recommended) or standard `net/http`; REST API with OpenAPI documentation
- **Identity and authentication:** Authula (self-hosted Go identity/authentication service; validate the integration and security posture through a proof of concept)
- **Authorization:** Authula RBAC foundation plus application-enforced tenant-aware permissions and business policies
- **ORM / data model:** Ent (entgo) for schema-driven typed entity access, relationships, generated client and privacy policies
- **Complex SQL:** sqlc for explicit, type-safe SQL used in reporting, reconciliation, accounting, bulk operations and performance-sensitive queries
- **Database:** PostgreSQL
- **Database driver:** pgx (used directly where needed and through the selected data-access integration)
- **Schema migrations:** Ent schema and Atlas-based versioned migrations; migration workflow to be confirmed in the implementation POC
- **Tenant isolation:** Shared PostgreSQL database/shared schema initially; tenant context, tenant-scoped repository/service access and PostgreSQL Row-Level Security (RLS) as defense in depth
- **Background processing:** Go workers; Asynq with Redis is the recommended initial job queue/scheduler, subject to POC
- **Network services:** FreeRADIUS, MikroTik RouterOS API, secure network connector, Go network integration workers
- **Customer portal and operator frontend:** Responsive web applications; frontend technology remains to be selected separately
- **Infrastructure:** Ubuntu, Docker Compose initially, Nginx, PostgreSQL, Redis, object storage, monitoring and centralized logs

Use a **Go modular monolith for the initial SaaS**, with RADIUS, network connectors, workers and other components separately deployable where operationally necessary. Avoid prematurely splitting the business application into microservices.

### 22.2 Logical System Architecture

```mermaid
flowchart TD
    A[Platform Admin] --> B[Management Application]
    C[WISP Operator] --> B
    D[Subscriber Portal] --> E[Customer Web Application]

    B --> F[Application API]
    E --> F

    F --> G[Identity and Tenant Management]
    F --> H[Subscriber CRM]
    F --> I[Billing and Payments]
    F --> J[Voucher Engine]
    F --> K[Network Management]
    F --> L[Reporting]

    G --> M[(PostgreSQL)]
    H --> M
    I --> M
    J --> M
    K --> M
    L --> M

    I --> N[Payment Gateways]
    K --> O[Network Command Queue]
    O --> P[Network Connector]
    O --> Q[Router API Workers]
    K --> R[RADIUS Infrastructure]

    S[Background Jobs] --> I
    S --> J
    S --> K
    S --> T[Notifications]
```

### 22.3 Modular Monolith Structure

```text
WispSaaS
│
├── Platform
│   ├── PlatformAdministration
│   ├── TenantProvisioning
│   ├── TenantManagement
│   ├── SaaSBilling
│   ├── SaaSPlans
│   ├── CustomerSuccess
│   ├── Support
│   └── PlatformAudit
│
├── Tenant
│   ├── BusinessProfile
│   ├── Staff
│   ├── Roles
│   ├── Locations
│   ├── Branding
│   └── Settings
│
├── Network
│   ├── Routers
│   ├── AccessPoints
│   ├── RouterProfiles
│   ├── Connectors
│   ├── RADIUS
│   ├── Hotspot
│   ├── PPPoE
│   ├── Sessions
│   └── Monitoring
│
├── CRM
│   ├── Subscribers
│   ├── SubscriberServices
│   ├── Contacts
│   ├── ServiceAddresses
│   └── CustomerHistory
│
├── Products
│   ├── ServicePackages
│   ├── Pricing
│   ├── PackageAvailability
│   └── Promotions
│
├── VoucherManagement
│   ├── VoucherBatches
│   ├── Vouchers
│   ├── VoucherSales
│   ├── Agents
│   └── Commission
│
├── Billing
│   ├── Invoices
│   ├── Payments
│   ├── SubscriberWallets
│   ├── BillingSchedules
│   ├── Adjustments
│   └── Reconciliation
│
├── CustomerPortal
├── Notifications
├── SupportTickets
├── Reporting
├── AuditLogging
└── Integrations
```

Each module should own its business rules and services. Modules communicate through application services and domain events rather than directly depending on unrelated implementation details.

### 22.4 Proposed Go Repository Structure


```text
wisp-saas/
├── cmd/
│   ├── api/                 # Main HTTP API entry point
│   ├── worker/              # Background job runner
│   ├── network-worker/      # Router/network tasks
│   └── radius/              # Optional separately deployable RADIUS integration service
├── internal/
│   ├── platform/            # Platform administration and SaaS control plane
│   ├── tenants/             # Tenant lifecycle, membership and context
│   ├── identity/            # Authula integration and identity mapping
│   ├── authorization/       # Tenant-aware permissions and policy checks
│   ├── subscribers/         # Subscriber CRM
│   ├── packages/            # Service plans and pricing
│   ├── vouchers/            # Voucher batches, lifecycle, sales
│   ├── billing/             # Invoices, billing schedules, allocations
│   ├── payments/            # Gateway integrations and reconciliation
│   ├── network/             # Routers, APs, sites and connectors
│   ├── radius/              # RADIUS identities, sessions and accounting
│   ├── pppoe/               # PPPoE service lifecycle
│   ├── notifications/       # Email, SMS and other channels
│   ├── support/             # Support/ticket domain
│   ├── reporting/           # Reports and analytics
│   ├── audit/               # Audit events and history
│   └── shared/              # Shared primitives, errors and utilities
├── ent/                     # Ent schema and generated client
├── sql/                     # sqlc query files and generated code
├── migrations/               # Versioned schema migrations
├── api/                     # OpenAPI specifications
├── configs/                  # Configuration templates
├── deployments/              # Docker Compose and deployment assets
└── docs/                     # Technical docs, decisions and runbooks
```

This is a proposed layout, not a requirement to create a separate Go package for every table. Module boundaries should follow business capabilities. Avoid importing internal implementation packages across modules where a public module service or interface is sufficient.

### 22.5 Data Access Guidelines (Ent + sqlc)

- Ent is the default for schema-defined entities, relationships, ordinary queries/mutations and generated typed CRUD operations.
- sqlc is used for queries that benefit from explicit SQL: financial ledger operations, reconciliation, reporting, usage aggregates, RADIUS accounting queries, large exports and bulk operations.
- Do not create competing write paths for the same business operation without a defined ownership boundary. Both Ent and sqlc must use the same transaction and consistency rules when they participate in one operation.
- Use PostgreSQL constraints, unique indexes, foreign keys and check constraints for invariants that can be enforced in the database.
- All financial and service-activation operations must use transactions and idempotency keys where applicable.
- Generated code is committed or regenerated in a deterministic CI process; generated artifacts must not be manually edited.
- ORM hooks are not the sole location for business-critical validation, authorization or audit behavior.

### 22.6 Tenant Context and PostgreSQL RLS

Every authenticated request must resolve an identity and an authorized tenant membership before tenant-scoped business processing. Tenant selection supplied by a URL, subdomain, header or client must be treated as a request to select a tenant—not proof of membership.

The API should establish a tenant context containing at minimum the tenant ID, authenticated user ID, membership ID, effective roles/permissions, request/correlation ID and any validated scope such as location. Services receive this context explicitly or through a controlled request context. Background jobs must carry and validate the tenant ID rather than running without tenant scope.

For RLS, the application must set tenant-scoped PostgreSQL session settings within the transaction and reliably reset/avoid leakage across pooled connections. Prefer transaction-scoped settings and ensure every tenant query executes inside the correctly scoped transaction. Use a non-owner application database role that does not bypass RLS. Validate with integration tests for cross-tenant reads, writes, joins, exports, jobs and connection pooling. RLS is defense-in-depth; service-layer checks and tenant-aware authorization remain required.

### 22.7 Identity, Organizations and RBAC (Authula)

Authula is the proposed self-hosted identity/authentication service. Its expected responsibilities are credential management, authentication, sessions, MFA, identity lifecycle, organization/membership capabilities and RBAC primitives. Final adoption is contingent on proof-of-concept tests covering supported APIs/SDKs, token/session validation, organization membership, role/permission management, revocation behavior, rate limiting, security maintenance and integration compatibility.

Authula is the identity source of truth. The application defines the WISP permission catalog and enforces tenant-aware authorization. The proof of concept must determine which tenant-scoped role assignments and organization membership capabilities can safely live in Authula. If Authula's tenant-scoped role/membership model does not meet our requirements, tenant membership and custom tenant roles/assignments will be stored in the SaaS PostgreSQL database and synchronized/linked to Authula identities. Do not assume a global Authula role alone is sufficient to authorize access within an ISP tenant.

Our application will maintain the business authorization model and tenant boundary. Proposed model:

- Platform roles: platform superadmin, platform operations, SaaS billing administrator, support agent and platform auditor.
- Tenant roles: owner, administrator, billing manager, cashier, customer support, network administrator, voucher manager, location manager and read-only staff.
- Permissions use module/action identifiers (e.g. `subscribers:view`, `subscribers:create`, `billing:payments:record`, `network:routers:configure`, `staff:roles:assign`). Permissions are application-defined; do not assume WISP-specific permissions are prebuilt in Authula.
- Custom tenant roles and permission assignments must be constrained: tenant administrators cannot grant platform permissions or exceed their own role-management authority.
- Tenant membership and active tenant selection must be validated server-side for every request.
- Platform support access to tenant data must be explicit, least-privilege, time-bounded where feasible, and audited.
- The frontend may hide unauthorized actions for UX, but all API endpoints, service methods and sensitive jobs enforce authorization server-side.

---

## 23. Core Database Design

Use a shared PostgreSQL database and schema initially. Tenant isolation must be enforced by tenant-aware application authorization and query patterns, and reinforced by PostgreSQL Row-Level Security (RLS) where practical. See Section 22.6 for tenant-context and connection-pooling requirements.

### 23.1 SaaS Platform Entities

| Entity | Purpose |
|---|---|
| Tenant | WISP business/workspace |
| TenantUser | Tenant staff membership |
| TenantRole | Tenant role definition |
| TenantPermission | Permissions |
| SaaSPlan | Subscription plan |
| PlanFeature | Features and limits |
| TenantSubscription | Tenant SaaS subscription |
| SaaSInvoice | Invoice issued to WISP |
| SaaSPayment | Payment for SaaS |
| SubscriptionUsage | Billable usage snapshots |
| TenantProvisioningTask | Workspace provisioning |
| TenantAuditLog | Tenant-level audit |
| PlatformAuditLog | Platform administrator audit |
| SupportTicket | WISP-to-platform support |
| TenantEntitlement | Current feature/limit entitlement |

### 23.2 Tenant Business Entities

| Entity | Purpose |
|---|---|
| BusinessProfile | Tenant business configuration |
| Location | Network and business location |
| StaffUser | Tenant staff |
| Subscriber | WISP's internet customer |
| SubscriberContact | Subscriber contacts |
| SubscriberAddress | Service address |
| SubscriberService | Internet subscription |
| ServicePackage | Internet plan |
| PackagePrice | Price configuration |
| PackageFeature | Speed, quota, duration, etc. |
| Router | Router management |
| RouterProfile | Router-specific profiles |
| AccessPoint | AP management |
| NetworkConnector | Secure network connector |
| NASDevice | RADIUS network access server |
| RADIUSUser | Authentication identity |
| RADIUSSession | Session record |
| ServiceUsage | Usage records |

### 23.3 Voucher Entities

| Entity | Purpose |
|---|---|
| VoucherBatch | Generated voucher group |
| Voucher | Individual voucher |
| VoucherSale | Voucher sale transaction |
| VoucherRedemption | Voucher activation |
| VoucherInventoryAllocation | Agent inventory allocation |
| SalesAgent | Sales agent |
| AgentSettlement | Agent settlement |
| AgentCommission | Commission calculation |

### 23.4 Financial Entities

| Entity | Purpose |
|---|---|
| SubscriberInvoice | Customer invoice |
| InvoiceLine | Invoice details |
| Payment | Subscriber payment |
| PaymentAllocation | Payment allocation to invoice |
| PaymentGatewayTransaction | Gateway transaction |
| Refund | Refund |
| FinancialAdjustment | Auditable adjustment |
| Wallet | Subscriber wallet |
| WalletTransaction | Immutable wallet ledger |
| BillingSchedule | Recurring billing schedule |
| ReconciliationBatch | Reconciliation run |
| ReconciliationItem | Matched/unmatched transaction |

### 23.5 Network Entities

| Entity | Purpose |
|---|---|
| Router | Physical/logical router |
| RouterConnection | API connection |
| RouterCommand | Command execution record |
| RouterCommandResult | Command result |
| RouterConfigurationSnapshot | Configuration snapshot |
| NetworkConnector | Connector installation |
| ConnectorHeartbeat | Connector health |
| NetworkEvent | Network event |
| Session | Internet session |
| SessionAccounting | Usage/accounting |
| RouterHealthSnapshot | CPU, RAM, uptime |
| APHealthSnapshot | AP monitoring |

---

## 24. Tenant Isolation and Security

Multi-tenancy is one of the most critical areas of the system.

### 24.1 Tenant Identification

Each authenticated tenant user is associated with one or more tenant memberships.

All tenant-owned records must have a Tenant ID.

Example:

```text
Subscriber
 ├── Id
 ├── TenantId
 ├── LocationId
 ├── SubscriberNumber
 ├── Name
 ├── Phone
 └── Status
```

### 24.2 Isolation Rules

- Tenant users cannot query another tenant's records.
- Tenant users cannot modify tenant IDs.
- Tenant users cannot bypass tenant filters through API endpoints.
- Tenant users cannot access another tenant's router credentials.
- Tenant users cannot download another tenant's exports.
- Tenant users cannot use another tenant's payment integration.
- Tenant users cannot view another tenant's support tickets.
- Background jobs must include explicit tenant context.
- Tenant context must be validated at every privileged boundary.

### 24.3 Platform Administration

Platform administrators can access tenant data only according to their platform permissions.

Sensitive operations must be audited:

- Tenant impersonation
- Tenant suspension
- Subscription changes
- Trial extension
- Tenant support access
- Tenant data export
- Tenant deletion
- Credential access
- Router command execution
- Financial adjustments

### 24.4 Authentication and Security

Recommended security features:

- Secure password hashing
- MFA for platform administrators
- Optional MFA for tenant owners
- OTP verification
- Session management
- Device/session revocation
- Rate limiting
- Brute-force protection
- Audit logging
- Encrypted credentials
- Secrets management
- HTTPS
- Secure cookies
- CSRF protection where applicable
- API authentication
- Payment webhook signature verification

---

## 25. Automated Tenant Provisioning

Tenant creation should be automated end-to-end.

### Provisioning Workflow

```mermaid
sequenceDiagram
    participant U as User
    participant A as Application
    participant I as Identity
    participant T as Tenant Service
    participant B as Billing
    participant N as Notifications

    U->>A: Register
    A->>I: Create user
    I-->>A: User created
    A->>T: Create tenant
    T->>T: Create business profile
    T->>T: Assign Tenant Owner
    T->>T: Create default settings
    T->>T: Initialize audit records
    A->>B: Create trial subscription
    B->>B: Assign trial entitlements
    A->>N: Send welcome notification
    A-->>U: Redirect to workspace
```

### Provisioning Requirements

The provisioning service must:

- Create the tenant
- Create the business profile
- Create the default location
- Assign the tenant owner
- Create default roles
- Create default settings
- Assign trial subscription
- Assign feature entitlements
- Initialize numbering sequences
- Create customer portal configuration
- Initialize onboarding progress
- Record provisioning history

Provisioning should be idempotent. Retrying a failed provisioning job should not create duplicate tenants, owners or subscription records.

If provisioning fails, the system should retry safely and report the failure to the platform operations dashboard.

---

## 26. Router Command Execution and Synchronization

Network operations must be asynchronous and auditable. A user should not directly trigger arbitrary commands against a router from the web request thread.

### Router Command Workflow

```mermaid
flowchart TD
    A[User requests router action] --> B[Validate tenant and permission]
    B --> C[Validate router and connection]
    C --> D[Create command record]
    D --> E[Publish to queue]
    E --> F[Network worker executes]
    F --> G[Record result]
    G --> H[Update router state]
    H --> I[Notify user]
```

Examples of commands:

- Create Hotspot user
- Create PPPoE account
- Suspend subscriber
- Reactivate subscriber
- Disconnect session
- Create queue
- Update profile
- Synchronize users
- Verify router configuration

### Command Statuses

```text
Queued
Processing
Succeeded
Failed
Cancelled
TimedOut
```

### Command Requirements

- Permission validation
- Tenant validation
- Router validation
- Command allowlisting
- Timeout
- Retry policy
- Idempotency
- Command status
- Result storage
- Error reporting
- Audit logging
- Rate limiting
- Per-router command throttling

Never allow SaaS users to execute unrestricted RouterOS scripts or shell commands through the management portal. Network commands should use approved templates, parameter validation and controlled execution.

---

## 27. Payment Integration Architecture

Payment gateways should be implemented using a provider abstraction so the SaaS can add or replace payment providers without redesigning billing.

```text
Billing Application
        │
        ▼
Payment Provider Interface
        │
 ┌──────┼──────────┐
 │      │          │
Paystack Flutterwave Monnify
 │      │          │
 └──────┼──────────┘
        │
        ▼
Webhook Processing
        │
        ▼
Payment Verification
        │
        ▼
Ledger / Invoice Allocation
        │
        ▼
Service Activation
```

### Payment Processing Rules

1. Payment initiation creates a payment record.
2. The gateway receives a unique reference.
3. The customer completes payment.
4. Gateway webhook is received.
5. The webhook signature is verified.
6. The transaction is verified against the provider.
7. Duplicate webhook events are rejected or safely ignored.
8. Payment record is updated.
9. Payment is allocated to invoice or service.
10. Internet service is activated or renewed.
11. Subscriber receives confirmation.
12. Reconciliation record is updated.

Payment webhooks must be idempotent. Repeated callbacks must never result in duplicate service activations, duplicate wallet credits or duplicate payment allocations.

---

## 28. Infrastructure and Deployment Architecture

### 28.1 Recommended Deployment Topology

- Internet / DNS / CDN / WAF
- Nginx / Reverse Proxy (TLS, routing, rate limiting)
- Web frontend (technology to be selected)
- API (application API)
- Background Workers (billing, notifications, provisioning)
- Network Workers (Router API, connectors)
- PostgreSQL (business data)
- Redis (cache, locks, queues)
- Object Storage (attachments, exports)
- RADIUS (authentication, accounting)

### 28.2 Deployment Components

| Component | Responsibility |
|---|---|
| Nginx | Reverse proxy and TLS |
| Web frontend | Platform administration and tenant management UI (framework to be selected) |
| API | Portal, integrations and external applications |
| PostgreSQL | Primary database |
| Redis | Cache, distributed locks, queue support |
| Background workers | Billing, provisioning and scheduled jobs |
| Message broker | Asynchronous command/event delivery |
| RADIUS | Network authentication and accounting |
| Object storage | Exports, documents, voucher PDFs |
| Monitoring | Logs, metrics, health and alerting |
| Backup system | Database and object-storage backups |

### 28.3 Environment Separation

Maintain separate environments:

- Development
- Testing
- Staging
- Production

Production data must not be copied to development environments without appropriate anonymization and authorization.

### 28.4 Monitoring

Monitor:

- Application uptime
- API latency
- Error rates
- Database health
- Database storage
- Queue depth
- Worker failures
- Router connection failures
- RADIUS availability
- Payment webhook failures
- Backup completion
- Tenant provisioning failures

---

## 29. Non-functional Requirements

| Requirement | Target |
|---|---|
| Availability | 99.9% target after production maturity |
| Tenant isolation | Mandatory |
| API security | Authentication and authorization on all protected endpoints |
| Financial integrity | Immutable transactions, auditable corrections |
| Performance | Common management operations within 2 seconds under normal load |
| Background operations | Asynchronous execution with retries |
| Scalability | Horizontally scalable application and workers |
| Backups | Automated and verified |
| Recovery | Documented recovery procedures |
| Security | MFA, encryption, audit, access control |
| Monitoring | Application, infrastructure, network and financial events |
| Mobile experience | Responsive operator and subscriber portals |
| Localization | Currency, timezone, date, phone and locale support |
| Data portability | Tenant export capability |
| API | Versioned and documented |
| Audit | Platform and tenant activity trails |

These are proposed engineering targets, to be validated during implementation and load testing.

---

## 30. Audit Trail and System History

Every important action should be traceable.

### Tenant Audit Events

- Subscriber created
- Subscriber modified
- Subscriber suspended
- Subscriber reactivated
- Package created
- Package modified
- Voucher batch generated
- Voucher revoked
- Payment recorded
- Refund issued
- Invoice modified
- Staff invited
- Permission changed
- Router connected
- Router configuration modified
- Session disconnected
- Tenant settings modified

### Platform Audit Events

- Tenant created
- Tenant suspended
- Trial extended
- Subscription changed
- Pricing changed
- Tenant support access initiated
- Tenant data exported
- Tenant deletion initiated
- SaaS payment adjusted
- Platform administrator permission changed

Audit records should include:

- Actor
- Tenant, where applicable
- Action
- Entity
- Entity ID
- Timestamp
- IP address
- User agent, where appropriate
- Before/after values for permitted fields
- Correlation ID
- Outcome

Sensitive credentials, passwords, OTPs, payment card information and secret tokens must never be written to audit logs.

---

## 31. Business Rules

### Tenant Rules

- Each tenant owns its business records.
- Tenant data cannot be accessed across tenants.
- Every tenant has at least one owner.
- Tenant subscription entitlements govern features and limits.
- Tenant suspension does not automatically destroy data.
- Tenant deletion requires a controlled retention process.

### Subscriber Rules

- Subscribers belong to one tenant.
- Subscribers may have multiple services.
- A service belongs to a subscriber.
- A service must reference an applicable package.
- Subscriber suspension must not automatically suspend unrelated services unless configured.

### Voucher Rules

- Voucher codes must be unique within the appropriate scope.
- Voucher credentials must not be predictable.
- A redeemed voucher cannot be redeemed again unless the product explicitly permits reusable vouchers.
- Voucher sales and voucher redemption are separate transactions.
- Revoked vouchers cannot authenticate.
- Expired vouchers cannot activate new sessions.
- Voucher batches must have traceable ownership.

### Billing Rules

- Invoice numbers must be unique within the tenant.
- Payments cannot be recorded without a payment record/reference.
- Payment allocations must not exceed available payment amounts.
- Refunds require original payment reference.
- Financial records are never silently deleted.
- SaaS billing and subscriber billing remain separate.
- Billing actions must be auditable.

### Network Rules

- Only authorized users can execute router operations.
- Network commands are validated.
- Router secrets are encrypted.
- Failed commands are recorded.
- Network state must be reconciled.
- Tenant subscription restrictions must be enforced.
- A SaaS suspension must not create unsafe or uncontrolled network behavior.

---

## 32. Product Development Roadmap

Build the platform in phases. This is the long-term specification, but launching everything at once would create unnecessary complexity and delay revenue.

### Phase 1 — SaaS Foundation

- SaaS registration
- Email verification
- Tenant provisioning
- Tenant owner
- Tenant roles
- Platform administrator
- Trial management
- SaaS plan management
- SaaS subscription
- Tenant dashboard
- Tenant audit log
- Business profile
- Locations
- Onboarding checklist

### Phase 2 — Hotspot Billing MVP

- MikroTik connection
- Router connection testing
- Hotspot management
- Package management
- Voucher generation
- Voucher batches
- Voucher printing
- QR codes
- Subscriber management
- Payment recording
- Basic invoicing
- Sales agents
- Dashboard
- Reports

### Phase 3 — Payments and Automation

- Paystack
- Flutterwave
- Monnify
- Webhook processing
- Payment verification
- Subscriber renewal
- Automated service activation
- Automated expiry
- Automated suspension
- Automated reconnection
- Notifications
- Customer portal
- Payment reconciliation

### Phase 4 — RADIUS and PPPoE

- Hosted RADIUS
- PPPoE subscriber management
- RADIUS accounting
- Session management
- Disconnect
- CoA
- Usage tracking
- Data quotas
- Multiple locations
- Router profiles
- Network synchronization

### Phase 5 — Enterprise and Network Operations

- Secure network connector
- Advanced network monitoring
- AP integrations
- Custom domains
- API access
- Advanced RBAC
- Bulk subscriber migration
- Scheduled reports
- Support tickets
- SLA
- Enterprise contracts
- Advanced financial reporting

---

## 33. MVP Definition — What Should Be Built First

The first commercially usable release should include:

1. Multi-tenant registration and provisioning
2. Tenant owner and staff access control
3. 14-day trial
4. Subscription plan and subscription management
5. Tenant onboarding wizard
6. MikroTik router integration
7. Hotspot management
8. Subscriber management
9. Package management
10. Voucher generation and inventory
11. Voucher sales
12. Manual payment recording
13. Payment gateway integration
14. Customer portal
15. Automated voucher activation
16. Subscriber suspension and reactivation
17. Dashboard and reports
18. Platform SaaS administration
19. Audit trails

### Features to Deliberately Defer

These are valuable but should not delay the first commercial launch:

- Full enterprise accounting
- Complex ERP integrations
- Sophisticated inventory procurement
- Field technician dispatch
- Native mobile apps
- Universal AP management
- AI network optimization
- Advanced predictive analytics
- Complex reseller hierarchies
- Multi-currency settlement
- Large enterprise data warehouses

---

## 34. MVP Acceptance Criteria

### SaaS Onboarding

- [ ] A new operator can register.
- [ ] Email verification works.
- [ ] A tenant workspace is automatically provisioned.
- [ ] The user becomes the tenant owner.
- [ ] The tenant receives a 14-day trial.
- [ ] Correct plan entitlements are applied.
- [ ] The onboarding checklist is displayed.

### Network Onboarding

- [ ] Tenant can register a MikroTik router.
- [ ] Tenant can test the connection.
- [ ] Connection credentials are encrypted.
- [ ] Router connection status is displayed.
- [ ] Tenant can configure hotspot integration.
- [ ] Router operations are logged.

### Package and Voucher

- [ ] Tenant can create an internet package.
- [ ] Tenant can create voucher batches.
- [ ] Voucher codes are securely generated.
- [ ] Voucher inventory is recorded.
- [ ] Vouchers can be printed.
- [ ] QR codes can be generated.
- [ ] Vouchers can be sold.
- [ ] Vouchers can be redeemed.
- [ ] Successful redemption activates service.
- [ ] Expired and revoked vouchers cannot authenticate.

### Subscriber Management

- [ ] Tenant can create subscribers.
- [ ] Subscriber can have internet services.
- [ ] Packages can be assigned.
- [ ] Subscribers can be suspended.
- [ ] Subscribers can be reactivated.
- [ ] Payment history is visible.
- [ ] Session history is visible.

### Payment and Billing

- [ ] Manual payment recording works.
- [ ] Payment gateway integration works.
- [ ] Gateway payment is verified.
- [ ] Duplicate payment notifications are handled.
- [ ] Payment is allocated correctly.
- [ ] Invoice is generated.
- [ ] Receipt is generated.
- [ ] Service is activated after successful payment.
- [ ] Payment reconciliation is possible.

### SaaS Billing

- [ ] Trial expiry is calculated correctly.
- [ ] Trial reminders are sent.
- [ ] Subscription invoice is generated.
- [ ] SaaS payment is verified.
- [ ] Subscription is renewed.
- [ ] Failed payment moves subscription to PastDue.
- [ ] Grace period is applied.
- [ ] Suspension occurs according to configured policy.
- [ ] Data remains recoverable.
- [ ] Reactivation works after payment.

### Security

- [ ] Tenant isolation is verified.
- [ ] Tenant cannot access another tenant's data.
- [ ] Staff roles are enforced.
- [ ] Router commands require permissions.
- [ ] Sensitive credentials are encrypted.
- [ ] Financial changes are auditable.
- [ ] Platform administrative actions are audited.
- [ ] Data export works.
- [ ] Backup and restore have been tested.

---

## 35. Final System Definition

The system is a cloud-hosted, multi-tenant WISP/ISP management and billing SaaS platform that enables internet service providers and WiFi operators to onboard their businesses, connect network infrastructure, manage subscribers, sell internet packages, generate and distribute vouchers, collect payments, automate subscriber services, monitor networks and manage daily operations.

The SaaS provider manages the platform itself, including tenant registration, provisioning, subscription plans, recurring SaaS billing, support, security, infrastructure, platform operations and customer success.

Each tenant operates an independent ISP business workspace with isolated subscriber data, network infrastructure, billing, vouchers, users, locations, reports, settings and integrations.

The platform supports the growth of an operator from a single-router hotspot business to a multi-location WISP with thousands of subscribers, multiple routers, RADIUS, PPPoE, automated billing, customer self-service and advanced network management.

### Recommended Product Hierarchy

#### Platform Owner

- SaaS Administration
- Tenant Management
- Plans & Pricing
- SaaS Subscriptions
- SaaS Billing
- Customer Success
- Platform Support
- Infrastructure & Monitoring

#### WISP Tenant

- Dashboard
- Subscribers
- Internet Services
- Packages & Pricing
- Hotspot & Vouchers
- PPPoE
- Billing & Invoicing
- Payments & Wallets
- Routers & APs
- RADIUS & Sessions
- Locations
- Staff & Roles
- Sales Agents
- Support
- Reports
- Settings

#### Subscriber Portal

- Registration & Login
- Internet Packages
- Voucher Redemption
- Payments
- Subscription Renewals
- Usage
- Account
- Support

---

## 36. Recommended Development Approach

Treat this document as the **Master System Specification**. The next development artifacts should be:

1. **Detailed PRD** — individual requirements, user stories and business rules for every module.
2. **Database design** — Ent schema definitions, PostgreSQL data model, constraints, indexes, tenant ownership rules and migration strategy.
3. **Application architecture** — Go modules, handlers, application services, authorization middleware, data-access patterns, APIs, workers and integrations.
4. **UI/UX specification** — dashboards, pages, forms, navigation and onboarding screens; select frontend framework separately.
5. **Implementation roadmap** — epics, milestones, dependencies and acceptance tests.
6. **MVP implementation** — begin with SaaS registration, tenant provisioning, subscription management and the MikroTik hotspot billing core.

### Recommended Technical Direction (Decision Baseline)

- Go backend
- Modular monolith
- Authula for identity/authentication, sessions, MFA and RBAC capabilities (adoption contingent on POC)
- PostgreSQL
- Ent ORM/code generation for schemas, entity relationships, standard CRUD and privacy policies
- sqlc for complex, explicit SQL queries, reports, reconciliation, accounting aggregates and bulk data operations
- pgx as PostgreSQL driver
- Atlas/Ent versioned migrations, after migration workflow is proven
- Tenant context middleware and tenant-scoped application services
- PostgreSQL RLS as defense in depth, not a substitute for application authorization
- Chi (`net/http`) as the recommended HTTP router
- Redis + Asynq as the recommended initial background-job infrastructure, pending POC
- REST API with OpenAPI documentation
- Docker-based deployment on Ubuntu behind Nginx
- Separately deployable RADIUS, network connector and worker processes where appropriate
- Frontend technology remains open and should be decided independently

This direction keeps the platform Go-native, provides typed database access and explicit SQL where needed, and supports module-by-module implementation without prematurely adopting microservices.
