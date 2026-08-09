import Link from "next/link";
import {
  Activity,
  ArrowRight,
  Banknote,
  Building2,
  CheckCircle2,
  Coffee,
  CreditCard,
  GraduationCap,
  KeyRound,
  LayoutDashboard,
  Network,
  Printer,
  Radio,
  Router,
  ShieldCheck,
  Smartphone,
  Ticket,
  Users,
  Wallet,
  Wifi,
  Zap,
} from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { SiteHeader } from "@/components/marketing/site-header";
import { SiteFooter } from "@/components/marketing/site-footer";
import { cn } from "@/lib/utils";

/* ── Content aligned to Syntropy business (Nigeria / WISP / venue) ── */

const heroBullets = [
  "Collect payments automatically — Paystack, Monnify, OPay & more",
  "Manage unlimited MikroTik sites from one Pulse dashboard",
  "White-label Gate captive portal — your brand, your customer journey",
  "Zero-touch .rsc bootstrap — live in minutes, even behind CGNAT",
];

const stack = [
  "MikroTik",
  "FreeRADIUS",
  "WireGuard",
  "Paystack",
  "Monnify",
  "OPay",
];

const metrics = [
  { value: "NGN", label: "Money in kobo — no float drift" },
  { value: "BYOK", label: "Your gateway keys, your settlement" },
  { value: "CGNAT", label: "Reverse WG tunnels that just work" },
  { value: "24/7", label: "RADIUS + CoA session control" },
];

const capabilityGroups: {
  id: string;
  title: string;
  blurb: string;
  items: { icon: typeof Wifi; title: string; desc: string }[];
}[] = [
  {
    id: "network",
    title: "Network & edge",
    blurb: "Fleet control for routers you already own.",
    items: [
      {
        icon: Router,
        title: "MikroTik Hotspot NAS",
        desc: "Hotspot profile, DHCP, walled garden, and captive login.html — provisioned from Core bootstrap scripts.",
      },
      {
        icon: Network,
        title: "WireGuard reverse tunnel",
        desc: "Management and CoA over WG. Routers behind 5G, Starlink, or CGNAT initiate the tunnel — no public IP required.",
      },
      {
        icon: Zap,
        title: "Zero-touch bootstrap",
        desc: "Generate ready-to-run .rsc for WAN, DNS, RADIUS, Hotspot, firewall, and telemetry. Paste once and go live.",
      },
      {
        icon: Radio,
        title: "Multi-site fleet",
        desc: "Sites, routers, online status, last handshake, and per-NAS identity — unlimited edges per organization.",
      },
    ],
  },
  {
    id: "auth",
    title: "Authentication",
    blurb: "RADIUS-first AAA with operator-grade controls.",
    items: [
      {
        icon: ShieldCheck,
        title: "FreeRADIUS SQL",
        desc: "Cleartext-Password provision, Session-Timeout, Mikrotik-Rate-Limit, interim accounting, and CoA disconnect.",
      },
      {
        icon: Ticket,
        title: "Voucher authentication",
        desc: "Batch codes for agents and owner print books. Redeem on Gate — inventory until use, then entitlement + RADIUS.",
      },
      {
        icon: Wifi,
        title: "Hotspot & PPPoE",
        desc: "One control plane for captive WiFi and framed broadband users with package snapshots and shared-user limits.",
      },
      {
        icon: Activity,
        title: "Live sessions",
        desc: "Online status from radacct, data used, time consumed, friendly display names, and one-click kick.",
      },
    ],
  },
  {
    id: "billing",
    title: "Billing & payments",
    blurb: "Ledger truth in kobo — BYOK settlement.",
    items: [
      {
        icon: CreditCard,
        title: "Multi-gateway BYOK",
        desc: "Paystack, Monnify, and OPay with your own credentials. Customer funds settle to you — Syntropy never holds the float.",
      },
      {
        icon: Smartphone,
        title: "Pay-to-connect Gate",
        desc: "Customer picks a package on the captive portal, pays, and gets online automatically — no manual approval.",
      },
      {
        icon: Wallet,
        title: "Agent prepaid wallets",
        desc: "Top up field agents; they issue vouchers against balance. No overspend, full wallet ledger, clear cash-in.",
      },
      {
        icon: Banknote,
        title: "P&L that matches ops",
        desc: "Gateway paid + agent top-ups + owner voucher redemptions − expenses. Group by day, site, package, or channel.",
      },
    ],
  },
  {
    id: "portal",
    title: "Captive portal & sales",
    blurb: "Mobile-first Gate built for CNA and real phones.",
    items: [
      {
        icon: LayoutDashboard,
        title: "Branded Gate",
        desc: "Per-site portal slug, packages, voucher redeem, and once-only hotspot login reveal after payment.",
      },
      {
        icon: Printer,
        title: "Voucher printing",
        desc: "Premium PDF grids and thermal-friendly codes for shops, hotels, and café counters.",
      },
      {
        icon: Users,
        title: "Agent desk",
        desc: "PIN login for resellers — issue batches, track wallet, sell offline without exposing full admin.",
      },
      {
        icon: KeyRound,
        title: "Subscribers & restore",
        desc: "Extend, revoke, rotate credentials, and restore tokens when phones randomize MAC addresses.",
      },
    ],
  },
  {
    id: "ops",
    title: "Operations & analytics",
    blurb: "Pulse for the people who keep sites online.",
    items: [
      {
        icon: Activity,
        title: "Pulse dashboard",
        desc: "Router metrics, telemetry push, online/offline fleet, and bootstrap status in one place.",
      },
      {
        icon: Radio,
        title: "RADIUS ops views",
        desc: "Org-scoped radcheck and radacct — auth attributes (passwords redacted) and accounting history.",
      },
      {
        icon: ShieldCheck,
        title: "Audit log",
        desc: "Bootstrap, wallet top-ups, kicks, and entitlement changes with actor and metadata.",
      },
      {
        icon: LayoutDashboard,
        title: "Team & roles",
        desc: "Org members, role-based write access, and settings for grace policy, comms, and branding.",
      },
    ],
  },
];

const whyItems = [
  {
    icon: ShieldCheck,
    title: "BYOK settlement",
    desc: "Your Paystack / Monnify / OPay keys. Revenue hits your merchant account — not a platform wallet we control.",
  },
  {
    icon: Network,
    title: "Built for Nigerian CGNAT",
    desc: "Public RADIUS Auth/Acct, CoA over WireGuard reverse tunnel. Starlink and 5G edges stay manageable.",
  },
  {
    icon: Banknote,
    title: "Kobo-accurate ledger",
    desc: "Integer kobo, outbox fulfillment, and revenue recognition that separates print inventory from cash-in.",
  },
  {
    icon: Zap,
    title: "Zero-touch MikroTik",
    desc: "One bootstrap script: Hotspot, RADIUS, WG, firewall, captive login, telemetry. Minutes, not truck rolls.",
  },
  {
    icon: Users,
    title: "Agents without leakage",
    desc: "Prepaid wallets and hashed voucher codes. Field sales scale without loose cash or untracked codes.",
  },
  {
    icon: Radio,
    title: "RADIUS-first hybrid AAA",
    desc: "Default multi-router enforcement with FreeRADIUS; socket mode when you need RouterOS-direct paths.",
  },
  {
    icon: LayoutDashboard,
    title: "Operator-grade Pulse",
    desc: "Sessions, subscribers, vouchers, P&L, and RADIUS tables — calm density, not a consumer app.",
  },
  {
    icon: Building2,
    title: "Multi-tenant orgs",
    desc: "Isolated orgs with their own sites, secrets, packages, and agents — ready for multi-location operators.",
  },
];

const solutions = [
  {
    icon: Coffee,
    title: "Cafés & restaurants",
    points: [
      "Voucher cards at the counter",
      "Short-duration packages",
      "Bandwidth caps per plan",
      "Simple agent or owner issue",
    ],
  },
  {
    icon: Building2,
    title: "Hotels & venues",
    points: [
      "Branded Gate per property",
      "Daily / weekly packages",
      "Multi-router floor coverage",
      "Live session kick for abuse",
    ],
  },
  {
    icon: GraduationCap,
    title: "Campuses & estates",
    points: [
      "Hotspot + PPPoE options",
      "Data and speed enforcement",
      "Subscriber extend / revoke",
      "RADIUS accounting history",
    ],
  },
  {
    icon: Radio,
    title: "WISPs & resellers",
    points: [
      "Multi-site fleet control",
      "Agent wallet economics",
      "P&L by site and package",
      "CGNAT-friendly remote ops",
    ],
  },
];

const steps = [
  {
    n: "01",
    title: "Create your organization",
    body: "Sign up, seal RADIUS secrets with KMS, and get an isolated workspace for sites, packages, and team members.",
  },
  {
    n: "02",
    title: "Add & provision routers",
    body: "Register each MikroTik NAS. Download the bootstrap .rsc — WireGuard, RADIUS, Hotspot, and Gate redirect configure themselves.",
  },
  {
    n: "03",
    title: "Configure plans & payments",
    body: "Create packages (duration, rate, data). Connect your own payment providers. Brand the Gate captive portal.",
  },
  {
    n: "04",
    title: "Go live & earn",
    body: "Customers pay or redeem vouchers and get online. You watch sessions, P&L, and agent sales in Pulse — settle to your own merchant account.",
  },
];

const suite = [
  {
    name: "Core",
    desc: "Go API, Postgres, KMS, outbox workers — the control plane brain.",
  },
  {
    name: "Edge",
    desc: "Hub-agent + router scripts: WG peers, CoA, telemetry, RouterOS API.",
  },
  {
    name: "Gate",
    desc: "Mobile captive portal: packages, pay, vouchers, credentials once.",
  },
  {
    name: "Radius",
    desc: "FreeRADIUS SQL for Auth/Acct and entitlement enforcement.",
  },
  {
    name: "Ledger",
    desc: "Payments, wallets, vouchers, and kobo-accurate financial truth.",
  },
  {
    name: "Pulse",
    desc: "Operator console: fleet, sessions, subscribers, P&L, audit.",
  },
];

const models = [
  {
    title: "Software platform",
    subtitle: "You bring MikroTik hardware — we run the control plane.",
    points: [
      "Full Pulse admin & agent desk",
      "Zero-touch bootstrap & WG mesh",
      "FreeRADIUS + Hotspot AAA",
      "BYOK multi-gateway payments",
      "Vouchers, sessions, P&L",
    ],
  },
  {
    title: "Multi-site operator",
    subtitle: "Scale locations without hiring a NOC for every edge.",
    points: [
      "Unlimited sites & routers",
      "Per-site Gate branding",
      "Agent POS at each location",
      "Centralized revenue & expenses",
      "RADIUS ops visibility",
    ],
  },
  {
    title: "Reseller / franchise",
    subtitle: "Issue inventory to field sellers with hard wallet limits.",
    points: [
      "Prepaid agent wallets",
      "Batch voucher issue & print",
      "Redeem on Gate → entitlement",
      "Commission-ready ledger trails",
      "No cash black box",
    ],
  },
];

export function LandingPage() {
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <SiteHeader />
      <main className="flex-1">
        {/* ── HERO ── */}
        <section className="relative overflow-hidden">
          <div
            className="pointer-events-none absolute inset-0"
            aria-hidden
            style={{
              backgroundImage:
                "radial-gradient(ellipse 80% 55% at 50% -15%, color-mix(in oklab, var(--primary) 22%, transparent), transparent)",
            }}
          />
          <div
            className="pointer-events-none absolute inset-0 opacity-[0.035]"
            aria-hidden
            style={{
              backgroundImage:
                "linear-gradient(to right, currentColor 1px, transparent 1px), linear-gradient(to bottom, currentColor 1px, transparent 1px)",
              backgroundSize: "64px 64px",
            }}
          />

          <div className="relative mx-auto w-full px-6 pb-16 pt-16 sm:px-10 sm:pb-24 sm:pt-24 lg:px-16 lg:pb-28 lg:pt-28 xl:px-24">
            <div className="grid items-center gap-12 lg:grid-cols-[1.1fr_0.9fr] lg:gap-16">
              <div className="space-y-7">
                <p className="inline-flex items-center gap-2 font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  <span
                    className="inline-flex size-2 rounded-full bg-primary shadow-[0_0_14px_var(--primary)]"
                    aria-hidden
                  />
                  Order in the network · Nigeria & beyond
                </p>
                <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-5xl lg:text-6xl xl:text-[3.5rem] xl:leading-[1.08]">
                  Turn your WiFi into a{" "}
                  <span className="text-primary">revenue stream</span>
                </h1>
                <p className="max-w-xl text-lg leading-relaxed text-muted-foreground text-pretty">
                  Syntropy is the control plane for hotspot and WISP operators —
                  captive portal billing, vouchers, FreeRADIUS, and MikroTik fleet
                  management. Customers pay; access provisions itself; you see
                  every naira.
                </p>
                <ul className="space-y-2.5">
                  {heroBullets.map((b) => (
                    <li key={b} className="flex items-start gap-2.5 text-sm sm:text-[15px]">
                      <CheckCircle2
                        className="mt-0.5 size-4 shrink-0 text-primary"
                        aria-hidden
                      />
                      <span className="text-foreground/90">{b}</span>
                    </li>
                  ))}
                </ul>
                <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
                  <Link
                    href="/get-started"
                    className={cn(
                      buttonVariants({ size: "lg" }),
                      "min-h-12 cursor-pointer gap-2 px-8 text-sm",
                    )}
                  >
                    Start free setup
                    <ArrowRight className="size-4" aria-hidden />
                  </Link>
                  <Link
                    href="#how"
                    className={cn(
                      buttonVariants({ size: "lg", variant: "outline" }),
                      "min-h-12 cursor-pointer px-8 text-sm",
                    )}
                  >
                    See how it works
                  </Link>
                </div>
                <p className="font-mono text-[11px] tracking-wide text-muted-foreground">
                  Works with {stack.join(" · ")}
                </p>
              </div>

              {/* Hero product snapshot */}
              <div className="relative">
                <div className="rounded-none border border-border bg-card/80 p-5 shadow-2xl sm:p-6">
                  <div className="flex items-center justify-between border-b border-border pb-4">
                    <div>
                      <p className="text-xs font-medium text-muted-foreground">
                        Pulse · Revenue overview
                      </p>
                      <p className="mt-1 font-mono text-2xl font-bold tracking-tight text-primary">
                        ₦248,500
                      </p>
                    </div>
                    <Badge
                      variant="outline"
                      className="rounded-none font-mono text-[10px] uppercase text-primary"
                    >
                      Live
                    </Badge>
                  </div>
                  <div className="mt-4 grid grid-cols-2 gap-3">
                    {[
                      { k: "Gateway paid", v: "₦162,000" },
                      { k: "Agent top-ups", v: "₦54,000" },
                      { k: "Vouchers redeemed", v: "₦32,500" },
                      { k: "Online sessions", v: "47" },
                    ].map((row) => (
                      <div
                        key={row.k}
                        className="border border-border/70 bg-background/50 px-3 py-3"
                      >
                        <p className="text-[11px] text-muted-foreground">{row.k}</p>
                        <p className="mt-1 font-mono text-sm font-semibold">{row.v}</p>
                      </div>
                    ))}
                  </div>
                  <div className="mt-4 space-y-2 border-t border-border pt-4">
                    {[
                      { t: "Instant settle", d: "BYOK — funds to your merchant" },
                      { t: "Multi-site", d: "One org, many MikroTik edges" },
                      { t: "Sales truth", d: "Day / site / package / channel" },
                    ].map((x) => (
                      <div key={x.t} className="flex items-start gap-3">
                        <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-primary" />
                        <div>
                          <p className="text-sm font-medium">{x.t}</p>
                          <p className="text-xs text-muted-foreground">{x.d}</p>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            </div>

            <div className="mx-auto mt-14 grid max-w-5xl grid-cols-2 border border-border/60 sm:mt-16 sm:grid-cols-4">
              {metrics.map((stat) => (
                <div
                  key={stat.label}
                  className="flex flex-col gap-1 border-border/60 px-4 py-5 sm:border-r sm:last:border-r-0 [&:nth-child(odd)]:border-r max-sm:[&:nth-child(-n+2)]:border-b"
                >
                  <span className="font-mono text-xl font-bold tracking-tight text-primary sm:text-2xl">
                    {stat.value}
                  </span>
                  <span className="text-xs leading-snug text-muted-foreground">
                    {stat.label}
                  </span>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── PLATFORM CAPABILITIES ── */}
        <section
          id="features"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Platform capabilities
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Everything you need to monetize WiFi
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Network, authentication, billing, captive portal, and analytics —
                one suite instead of five disconnected tools.
              </p>
            </div>

            <div className="mt-14 space-y-16">
              {capabilityGroups.map((group) => (
                <div key={group.id} id={group.id} className="scroll-mt-24">
                  <div className="mb-8 flex flex-col gap-1 sm:flex-row sm:items-end sm:justify-between">
                    <div>
                      <h3 className="text-xl font-semibold tracking-tight sm:text-2xl">
                        {group.title}
                      </h3>
                      <p className="mt-1 text-sm text-muted-foreground">
                        {group.blurb}
                      </p>
                    </div>
                  </div>
                  <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
                    {group.items.map((item) => (
                      <div
                        key={item.title}
                        className="group border border-border/70 bg-card/30 p-5 transition-colors hover:border-primary/40 hover:bg-card/60"
                      >
                        <div className="mb-4 inline-flex size-10 items-center justify-center border border-border bg-background">
                          <item.icon className="size-5 text-primary" aria-hidden />
                        </div>
                        <h4 className="text-[15px] font-semibold tracking-tight">
                          {item.title}
                        </h4>
                        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                          {item.desc}
                        </p>
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── WHY SYNTROPY ── */}
        <section
          id="why"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Why Syntropy
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Built for Nigerian operators & venue owners
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Purpose-built for the realities of hotspot and WISP business —
                mobile payments, CGNAT edges, agent sales, and MikroTik you already
                run.
              </p>
            </div>
            <div className="mt-14 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
              {whyItems.map((item) => (
                <div key={item.title} className="border border-border/70 p-5">
                  <item.icon className="size-5 text-primary" aria-hidden />
                  <h3 className="mt-4 text-base font-semibold tracking-tight">
                    {item.title}
                  </h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {item.desc}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── SOLUTIONS ── */}
        <section
          id="solutions"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Solutions
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Perfect for your business model
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Whether you run a single café or a multi-city WISP — Syntropy
                adapts to how you sell access.
              </p>
            </div>
            <div className="mt-14 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
              {solutions.map((s) => (
                <div
                  key={s.title}
                  className="flex flex-col border border-border/70 bg-card/20 p-6"
                >
                  <s.icon className="size-6 text-primary" aria-hidden />
                  <h3 className="mt-4 text-lg font-semibold tracking-tight">
                    {s.title}
                  </h3>
                  <ul className="mt-4 flex-1 space-y-2.5">
                    {s.points.map((p) => (
                      <li
                        key={p}
                        className="flex items-start gap-2 text-sm text-muted-foreground"
                      >
                        <CheckCircle2
                          className="mt-0.5 size-3.5 shrink-0 text-primary/80"
                          aria-hidden
                        />
                        {p}
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── HOW IT WORKS ── */}
        <section
          id="how"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                How it works
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Up and running in four steps
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                From sign-up to collecting revenue — without truck rolls or manual
                bank matching.
              </p>
            </div>
            <div className="mt-14 grid gap-8 md:grid-cols-2 lg:grid-cols-4 lg:gap-6">
              {steps.map((s, i) => (
                <div key={s.n} className="relative">
                  {i < steps.length - 1 && (
                    <div className="pointer-events-none absolute right-0 top-6 hidden h-px w-full translate-x-1/2 bg-gradient-to-r from-primary/35 to-transparent lg:block" />
                  )}
                  <p className="font-mono text-3xl font-bold tracking-tight text-primary/25">
                    {s.n}
                  </p>
                  <h3 className="mt-3 text-lg font-semibold tracking-tight">
                    {s.title}
                  </h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {s.body}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── SUITE ── */}
        <section
          id="suite"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                The Syntropy suite
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                One product language. One control plane.
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Six named surfaces — Core, Edge, Gate, Radius, Ledger, Pulse —
                so your team always knows what owns what.
              </p>
            </div>
            <div className="mt-14 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {suite.map((p) => (
                <div
                  key={p.name}
                  className="border border-border/70 bg-card/30 px-5 py-5"
                >
                  <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                    Syntropy {p.name}
                  </p>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {p.desc}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── ENGAGEMENT MODELS ── */}
        <section
          id="models"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Engagement models
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Tailored to how you operate
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Start with software on your own hardware. Grow into multi-site and
                agent networks without changing platforms.
              </p>
            </div>
            <div className="mt-14 grid gap-6 lg:grid-cols-3">
              {models.map((m) => (
                <div
                  key={m.title}
                  className="flex flex-col border border-border bg-card/40 p-6"
                >
                  <h3 className="text-xl font-semibold tracking-tight">{m.title}</h3>
                  <p className="mt-2 text-sm text-muted-foreground">{m.subtitle}</p>
                  <ul className="mt-6 flex-1 space-y-2.5">
                    {m.points.map((p) => (
                      <li
                        key={p}
                        className="flex items-start gap-2 text-sm text-foreground/90"
                      >
                        <CheckCircle2
                          className="mt-0.5 size-3.5 shrink-0 text-primary"
                          aria-hidden
                        />
                        {p}
                      </li>
                    ))}
                  </ul>
                  <Link
                    href="/get-started"
                    className={cn(
                      buttonVariants({ variant: "outline", size: "lg" }),
                      "mt-8 min-h-11 w-full cursor-pointer justify-center",
                    )}
                  >
                    Get started
                  </Link>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── CTA ── */}
        <section className="border-t border-border/50 py-20 sm:py-28">
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="relative overflow-hidden border border-primary/25 bg-card/50 px-6 py-14 text-center sm:px-12 sm:py-16">
              <div
                className="pointer-events-none absolute inset-0 opacity-40"
                aria-hidden
                style={{
                  backgroundImage:
                    "radial-gradient(ellipse 70% 80% at 50% 100%, color-mix(in oklab, var(--primary) 20%, transparent), transparent)",
                }}
              />
              <div className="relative mx-auto max-w-2xl space-y-6">
                <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  Order in the network
                </p>
                <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">
                  Ready to stop leaking hotspot revenue?
                </h2>
                <p className="text-muted-foreground">
                  Create your organization, provision the first router, and take
                  your first automated payment — with your own gateway keys.
                </p>
                <div className="flex flex-col items-center justify-center gap-3 sm:flex-row">
                  <Link
                    href="/get-started"
                    className={cn(
                      buttonVariants({ size: "lg" }),
                      "min-h-12 cursor-pointer gap-2 px-8",
                    )}
                  >
                    Create organization
                    <ArrowRight className="size-4" aria-hidden />
                  </Link>
                  <Link
                    href="/login"
                    className={cn(
                      buttonVariants({ size: "lg", variant: "outline" }),
                      "min-h-12 cursor-pointer px-8",
                    )}
                  >
                    Operator sign in
                  </Link>
                </div>
              </div>
            </div>
          </div>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}
