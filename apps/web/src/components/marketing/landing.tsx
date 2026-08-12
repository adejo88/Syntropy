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
  LayoutDashboard,
  Network,
  Radio,
  Router,
  ShieldCheck,
  Smartphone,
  Sparkles,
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

/* ── Streamlined high-impact content aligned to Syntropy ── */

const stack = [
  "MikroTik RouterOS",
  "FreeRADIUS",
  "WireGuard CGNAT",
  "Paystack",
  "Monnify",
  "OPay",
];

const stats = [
  { value: "BYOK", title: "Direct Settlement", desc: "Funds go straight to your merchant bank account." },
  { value: "CGNAT", title: "Reverse WG Mesh", desc: "No public IPs needed. Starlink & 5G edges just work." },
  { value: "RADIUS", title: "FreeRADIUS AAA", desc: "Real-time CoA disconnect & speed limit enforcement." },
  { value: "0-Touch", title: "Single Script Setup", desc: "One .rsc bootstrap configures Hotspot & RADIUS." },
];

const keyFeatures = [
  {
    icon: Router,
    tag: "EDGE FLEET",
    title: "MikroTik Zero-Touch Bootstrap",
    desc: "Generate ready-to-run .rsc scripts for Hotspot, DHCP, RADIUS secrets, and telemetry. Routers connect back automatically over WireGuard tunnels.",
  },
  {
    icon: Smartphone,
    tag: "CAPTIVE PORTAL",
    title: "Automated Pay-to-Connect Gate",
    desc: "Branded captive portals optimized for iOS & Android CNA popups. Customers pick a package, pay via Paystack/Monnify/OPay, and get connected instantly.",
  },
  {
    icon: ShieldCheck,
    tag: "AAA ENGINE",
    title: "Operator-Grade FreeRADIUS SQL",
    desc: "Complete session AAA with cleartext password provision, session timeouts, MikroTik rate limits, interim accounting, and one-click CoA disconnect.",
  },
  {
    icon: CreditCard,
    tag: "KOBO LEDGER",
    title: "BYOK Settlement & Financial Truth",
    desc: "Connect your own payment gateway credentials. Zero float risk — funds hit your account directly. Full P&L breakdown by site, package, and channel.",
  },
  {
    icon: Wallet,
    tag: "RESALE NETWORK",
    title: "Prepaid Agent Wallets & Vouchers",
    desc: "Issue voucher batches or empower field agents with prepaid reseller wallets. Print thermal codes or issue electronically with zero cash leakage.",
  },
  {
    icon: LayoutDashboard,
    tag: "PULSE CONSOLE",
    title: "Centralized Multi-Site Dashboard",
    desc: "Control unlimited locations from one calm, dark-mode operator console. Monitor live user sessions, router status, and financial health in real time.",
  },
];

const steps = [
  {
    n: "01",
    title: "Bootstrap your router",
    body: "Register your MikroTik NAS in Pulse and paste the generated .rsc script into RouterOS terminal.",
  },
  {
    n: "02",
    title: "Set packages & payments",
    body: "Create bandwidth plans (time, speed, data limits) and link your Paystack, Monnify, or OPay keys.",
  },
  {
    n: "03",
    title: "Collect automated revenue",
    body: "Users connect to WiFi, pay on Gate captive portal or redeem vouchers, and browse immediately.",
  },
];

const solutions = [
  {
    icon: Coffee,
    title: "Cafés & Hospitality",
    desc: "Counter voucher cards, short-duration high-speed packages, and branded venue portals.",
    points: ["Branded property portal", "Bandwidth caps per tier", "Voucher print cards"],
  },
  {
    icon: Radio,
    title: "WISPs & ISPs",
    desc: "Multi-site router fleet control, CGNAT reverse tunnels, and FreeRADIUS session AAA.",
    points: ["WireGuard CGNAT mesh", "RADIUS CoA kick", "Subscribers & PPPoE"],
  },
  {
    icon: GraduationCap,
    title: "Estates & Campuses",
    desc: "High-density hotspot coverage, agent reseller networks, and centralized P&L reporting.",
    points: ["Agent reseller desk", "Multi-router coverage", "Live session analytics"],
  },
];

const models = [
  {
    title: "Single Venue / Hotspot",
    subtitle: "Ideal for individual cafés, hotels, or small hotspot owners.",
    featured: false,
    points: [
      "Pulse admin & agent desk",
      "MikroTik zero-touch bootstrap",
      "Pay-to-connect Gate captive portal",
      "BYOK gateway settlement",
    ],
  },
  {
    title: "Multi-Site Operator",
    subtitle: "For growing WISP networks and multi-location operators.",
    featured: true,
    points: [
      "Unlimited sites & MikroTik edges",
      "WireGuard CGNAT reverse mesh",
      "FreeRADIUS SQL AAA engine",
      "Agent wallet & reseller desk",
      "Full P&L & accounting ledger",
    ],
  },
  {
    title: "Enterprise / Reseller",
    subtitle: "Custom deployments for franchise groups and large ISPs.",
    featured: false,
    points: [
      "Dedicated cloud infrastructure",
      "Custom gateway integrations",
      "Agent POS print integrations",
      "Priority SLA & NOC support",
    ],
  },
];

export function LandingPage() {
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground selection:bg-primary/20 selection:text-primary">
      <SiteHeader />
      <main className="flex-1">
        {/* ── WIDE HERO SECTION ── */}
        <section className="relative overflow-hidden pt-16 pb-20 sm:pt-24 sm:pb-28 lg:pt-28 lg:pb-36 border-b border-border/50">
          {/* Ambient Radial Background with Pulse Glow */}
          <div
            className="pointer-events-none absolute inset-0 -z-10 animate-pulse-glow"
            aria-hidden
            style={{
              backgroundImage:
                "radial-gradient(ellipse 80% 50% at 50% -10%, color-mix(in oklab, var(--primary) 25%, transparent), transparent)",
            }}
          />
          {/* Subtle Technical Grid Overlay */}
          <div
            className="pointer-events-none absolute inset-0 -z-10 opacity-[0.03] dark:opacity-[0.05]"
            aria-hidden
            style={{
              backgroundImage:
                "linear-gradient(to right, currentColor 1px, transparent 1px), linear-gradient(to bottom, currentColor 1px, transparent 1px)",
              backgroundSize: "64px 64px",
            }}
          />

          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20 text-center">
            {/* Top Tag Pill */}
            <div className="inline-flex items-center gap-2 border border-primary/30 bg-primary/10 px-4 py-1.5 font-mono text-xs font-medium text-primary shadow-[0_0_15px_color-mix(in_oklab,var(--primary)_15%,transparent)] backdrop-blur-md transition-transform duration-300 hover:scale-105">
              <span className="relative flex size-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-primary opacity-75" />
                <span className="relative inline-flex size-2 rounded-full bg-primary" />
              </span>
              <span>Syntropy Control Plane · Enterprise WiFi & Hotspot AAA</span>
            </div>

            {/* Expansive Headline */}
            <h1 className="mt-8 text-4xl font-semibold tracking-tight sm:text-6xl lg:text-7xl xl:text-8xl leading-[1.05] text-balance">
              Run your WiFi hotspot business{" "}
              <span className="text-primary bg-clip-text text-transparent bg-gradient-to-r from-primary via-primary/90 to-sky-400 font-bold">
                on autopilot
              </span>
            </h1>

            {/* Focused Subtitle */}
            <p className="mx-auto mt-6 max-w-3xl text-lg text-muted-foreground sm:text-xl leading-relaxed text-pretty">
              Syntropy is the control plane for hotspot and WISP operators — captive portal billing,
              instant vouchers, FreeRADIUS AAA, and MikroTik fleet management. Customers pay; access
              provisions itself; you see every naira.
            </p>


            {/* Primary Action Buttons */}
            <div className="mt-10 flex flex-col items-center justify-center gap-4 sm:flex-row">
              <Link
                href="/get-started"
                className={cn(
                  buttonVariants({ size: "lg" }),
                  "group min-h-13 w-full sm:w-auto cursor-pointer gap-2.5 px-9 text-base font-medium shadow-lg shadow-primary/25 transition-all duration-200 hover:scale-[1.02] hover:shadow-primary/40 active:scale-[0.98]",
                )}
              >
                Start free setup
                <ArrowRight className="size-4 transition-transform duration-200 group-hover:translate-x-1" aria-hidden />
              </Link>
              <Link
                href="#features"
                className={cn(
                  buttonVariants({ size: "lg", variant: "outline" }),
                  "min-h-13 w-full sm:w-auto cursor-pointer px-9 text-base font-medium border-border/80 hover:bg-muted/80 transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]",
                )}
              >
                Explore platform
              </Link>
            </div>

            {/* Wide Supported Integrations Ticker */}
            <div className="mt-12 flex flex-wrap items-center justify-center gap-3 border-t border-border/40 pt-8">
              <span className="font-mono text-xs text-muted-foreground uppercase tracking-widest mr-2">
                Integrates natively with:
              </span>
              {stack.map((item) => (
                <span
                  key={item}
                  className="inline-flex items-center gap-1.5 border border-border/70 bg-card/40 px-3.5 py-1.5 font-mono text-xs text-foreground/90 transition-all duration-200 hover:border-primary/50 hover:bg-card/70 hover:scale-105"
                >
                  <span className="size-1.5 rounded-full bg-primary" />
                  {item}
                </span>
              ))}
            </div>

            {/* Wide Highlights Grid */}
            <div className="mt-16 grid grid-cols-2 gap-4 sm:grid-cols-4 text-left border border-border/70 bg-card/40 p-2 shadow-xl backdrop-blur-md">
              {stats.map((s) => (
                <div
                  key={s.value}
                  className="p-5 border border-border/40 bg-card/60 transition-all duration-300 hover:-translate-y-1 hover:bg-card/90 hover:border-primary/40 hover:shadow-md"
                >
                  <span className="font-mono text-xl font-bold tracking-tight text-primary sm:text-2xl">
                    {s.value}
                  </span>
                  <h4 className="mt-1 text-sm font-semibold text-foreground">
                    {s.title}
                  </h4>
                  <p className="mt-1 text-xs text-muted-foreground leading-relaxed">
                    {s.desc}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── CORE FEATURES (AIRY 3x2 GRID WITH MOTION) ── */}
        <section id="features" className="scroll-mt-20 py-24 sm:py-32">
          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20">
            <div className="max-w-3xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Platform Capabilities
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Everything you need to run profitable WiFi
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Eliminate fragmented third-party tools. Syntropy brings router control, billing,
                captive portals, and agent distribution into one unified plane.
              </p>
            </div>

            <div className="mt-16 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {keyFeatures.map((feat) => (
                <div
                  key={feat.title}
                  className="group relative flex flex-col justify-between border border-border/70 bg-card/30 p-7 transition-all duration-300 hover:-translate-y-1.5 hover:border-primary/60 hover:bg-card/70 hover:shadow-xl hover:shadow-primary/10"
                >
                  <div>
                    <div className="mb-6 flex items-center justify-between">
                      <div className="inline-flex size-11 items-center justify-center border border-primary/30 bg-primary/10 text-primary transition-transform duration-300 group-hover:scale-110 group-hover:rotate-3">
                        <feat.icon className="size-5" aria-hidden />
                      </div>
                      <Badge
                        variant="outline"
                        className="rounded-none font-mono text-[10px] text-primary uppercase border-primary/30 bg-primary/5 transition-colors group-hover:bg-primary/15"
                      >
                        {feat.tag}
                      </Badge>
                    </div>
                    <h3 className="text-xl font-semibold tracking-tight text-foreground transition-colors group-hover:text-primary">
                      {feat.title}
                    </h3>
                    <p className="mt-3 text-sm text-muted-foreground leading-relaxed">
                      {feat.desc}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── 3-STEP WORKFLOW ── */}
        <section id="how" className="scroll-mt-20 border-y border-border/50 py-24 sm:py-32 bg-muted/10">
          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20">
            <div className="max-w-3xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Simple Deployment
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Up and running in minutes
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                No costly truck rolls or complex server setups. Three quick steps to start accepting payments.
              </p>
            </div>

            <div className="mt-16 grid gap-8 md:grid-cols-3">
              {steps.map((st) => (
                <div
                  key={st.n}
                  className="group relative border border-border/70 bg-card/40 p-8 transition-all duration-300 hover:-translate-y-1.5 hover:border-primary/60 hover:bg-card/80 hover:shadow-lg"
                >
                  <div className="flex items-center justify-between mb-6">
                    <span className="font-mono text-4xl font-bold tracking-tight text-primary/30 group-hover:text-primary transition-colors duration-300">
                      {st.n}
                    </span>
                    <span className="font-mono text-xs text-muted-foreground uppercase border border-border px-2.5 py-1 transition-colors group-hover:border-primary/40 group-hover:text-foreground">
                      Step {st.n}
                    </span>
                  </div>
                  <h3 className="text-xl font-semibold tracking-tight">
                    {st.title}
                  </h3>
                  <p className="mt-3 text-sm text-muted-foreground leading-relaxed">
                    {st.body}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── BUSINESS SOLUTIONS ── */}
        <section id="solutions" className="scroll-mt-20 py-24 sm:py-32">
          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20">
            <div className="max-w-3xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Use Cases
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Tailored for every network scale
              </h2>
            </div>

            <div className="mt-16 grid gap-8 lg:grid-cols-3">
              {solutions.map((sol) => (
                <div
                  key={sol.title}
                  className="group flex flex-col justify-between border border-border/70 bg-card/20 p-8 transition-all duration-300 hover:-translate-y-1.5 hover:border-primary/60 hover:bg-card/50 hover:shadow-xl hover:shadow-primary/5"
                >
                  <div>
                    <div className="mb-6 inline-flex size-12 items-center justify-center border border-primary/30 bg-primary/10 text-primary transition-transform duration-300 group-hover:scale-110">
                      <sol.icon className="size-6" aria-hidden />
                    </div>
                    <h3 className="text-2xl font-semibold tracking-tight">
                      {sol.title}
                    </h3>
                    <p className="mt-3 text-sm text-muted-foreground leading-relaxed">
                      {sol.desc}
                    </p>
                    <ul className="mt-6 space-y-3 border-t border-border/40 pt-6">
                      {sol.points.map((pt) => (
                        <li key={pt} className="flex items-center gap-3 text-sm text-foreground/90">
                          <CheckCircle2 className="size-4 text-primary shrink-0 transition-transform duration-200 group-hover:scale-110" />
                          <span>{pt}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── PRICING & TIERS ── */}
        <section id="models" className="scroll-mt-20 border-t border-border/50 py-24 sm:py-32 bg-muted/10">
          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20">
            <div className="max-w-3xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Engagement Models
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Scale as your WiFi network grows
              </h2>
            </div>

            <div className="mt-16 grid gap-8 lg:grid-cols-3">
              {models.map((m) => (
                <div
                  key={m.title}
                  className={cn(
                    "group relative flex flex-col justify-between border p-8 transition-all duration-300 hover:-translate-y-1.5",
                    m.featured
                      ? "border-primary bg-card/90 shadow-2xl shadow-primary/10"
                      : "border-border/70 bg-card/40 hover:border-primary/50 hover:shadow-xl",
                  )}
                >
                  {m.featured && (
                    <div className="absolute -top-3.5 left-8 inline-flex items-center gap-1 bg-primary px-3.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-primary-foreground shadow-sm">
                      <Sparkles className="size-3 animate-pulse" /> Most Popular
                    </div>
                  )}
                  <div>
                    <h3 className="text-2xl font-semibold tracking-tight">{m.title}</h3>
                    <p className="mt-2 text-sm text-muted-foreground">{m.subtitle}</p>
                    <ul className="mt-8 space-y-3.5 border-t border-border/40 pt-6">
                      {m.points.map((pt) => (
                        <li key={pt} className="flex items-start gap-3 text-sm text-foreground/90">
                          <CheckCircle2 className="mt-0.5 size-4 text-primary shrink-0" />
                          <span className="leading-snug">{pt}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                  <Link
                    href="/get-started"
                    className={cn(
                      buttonVariants({
                        variant: m.featured ? "default" : "outline",
                        size: "lg",
                      }),
                      "mt-10 min-h-12 w-full cursor-pointer justify-center font-medium shadow-sm transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]",
                    )}
                  >
                    Get started
                  </Link>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ── BOTTOM CALL TO ACTION ── */}
        <section className="py-24 sm:py-32">
          <div className="mx-auto w-full max-w-7xl px-6 sm:px-12 lg:px-16 xl:px-20">
            <div className="relative overflow-hidden border border-primary/30 bg-card/60 px-8 py-16 text-center sm:px-16 sm:py-20 shadow-2xl backdrop-blur-md">
              <div
                className="pointer-events-none absolute inset-0 opacity-30 animate-pulse-glow"
                aria-hidden
                style={{
                  backgroundImage:
                    "radial-gradient(ellipse 70% 80% at 50% 100%, color-mix(in oklab, var(--primary) 25%, transparent), transparent)",
                }}
              />
              <div className="relative mx-auto max-w-3xl space-y-6">
                <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  Order in the network
                </p>
                <h2 className="text-3xl font-semibold tracking-tight sm:text-5xl lg:text-6xl">
                  Ready to automate your hotspot revenue?
                </h2>
                <p className="text-muted-foreground text-base sm:text-lg">
                  Create your organization, provision your first MikroTik router, and accept payments directly into your merchant account.
                </p>
                <div className="flex flex-col items-center justify-center gap-4 sm:flex-row pt-4">
                  <Link
                    href="/get-started"
                    className={cn(
                      buttonVariants({ size: "lg" }),
                      "group min-h-13 w-full sm:w-auto cursor-pointer gap-2.5 px-9 text-base font-medium shadow-lg shadow-primary/25 transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]",
                    )}
                  >
                    Create organization
                    <ArrowRight className="size-4 transition-transform duration-200 group-hover:translate-x-1" aria-hidden />
                  </Link>
                  <Link
                    href="/login"
                    className={cn(
                      buttonVariants({ size: "lg", variant: "outline" }),
                      "min-h-13 w-full sm:w-auto cursor-pointer px-9 text-base font-medium border-border/80 hover:bg-muted/80 transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]",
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

