import Link from "next/link";
import {
  ArrowRight,
  Banknote,
  CheckCircle2,
  CreditCard,
  Globe,
  Printer,
  Radio,
  Router,
  ShieldCheck,
  Smartphone,
  Timer,
  Wifi,
  Zap,
} from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import { SiteHeader } from "@/components/marketing/site-header";
import { SiteFooter } from "@/components/marketing/site-footer";
import { cn } from "@/lib/utils";

/* ── Data ── */

const benefits = [
  {
    icon: CreditCard,
    title: "Automated payments",
    desc: "Customers pay via card, USSD, or bank transfer — Syntropy handles the rest. No manual checking, no spreadsheets.",
  },
  {
    icon: Wifi,
    title: "Instant WiFi access",
    desc: "Payment confirmed? They're online. Syntropy provisions access in under 10 seconds, automatically.",
  },
  {
    icon: Printer,
    title: "Voucher sales for agents",
    desc: "Your field agents sell voucher codes from prepaid wallets. Print thermal receipts or PDF grids — no cash handling risk.",
  },
  {
    icon: Router,
    title: "Multi-site fleet control",
    desc: "Manage all your MikroTik routers from one dashboard. Even routers behind CGNAT or 5G/Starlink connections.",
  },
  {
    icon: Banknote,
    title: "Revenue tracking",
    desc: "See exactly how much each site, package, and agent earns. Track expenses and view P&L in real-time.",
  },
  {
    icon: ShieldCheck,
    title: "Your keys, your money",
    desc: "Connect your own Paystack account. Payments go straight to you — Syntropy never touches customer funds.",
  },
];

const steps = [
  {
    n: "1",
    title: "Add your routers",
    body: "Connect your MikroTik devices in minutes. Syntropy generates all the config scripts — just paste and go.",
  },
  {
    n: "2",
    title: "Create your packages",
    body: "Set up WiFi packages with pricing, speed limits, and duration. Hourly, daily, weekly, monthly — whatever sells.",
  },
  {
    n: "3",
    title: "Start selling",
    body: "Share your captive portal link. Customers see packages, pay instantly, and get online. You see the revenue flow in.",
  },
];

const operatorProblems = [
  "Manually checking bank alerts before giving access",
  "Voucher books that don't reconcile with router sessions",
  "No idea which site is making money and which isn't",
  "Agents collecting cash with no accountability",
  "Routers you can't reach because they're behind CGNAT",
  "Different tools for hotspot WiFi and PPPoE broadband",
];

const metrics = [
  { value: "< 10s", label: "Payment to WiFi access" },
  { value: "₦0", label: "Lost to manual errors" },
  { value: "24/7", label: "Automated access control" },
  { value: "100%", label: "Payment reconciliation" },
];

/* ── Component ── */

export function LandingPage() {
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <SiteHeader />
      <main className="flex-1">
        {/* ═══════════ HERO ═══════════ */}
        <section className="relative overflow-hidden">
          {/* Gradient mesh */}
          <div
            className="pointer-events-none absolute inset-0"
            aria-hidden
            style={{
              backgroundImage:
                "radial-gradient(ellipse 80% 60% at 50% -20%, color-mix(in oklab, var(--primary) 25%, transparent), transparent)",
            }}
          />
          {/* Grid pattern */}
          <div
            className="pointer-events-none absolute inset-0 opacity-[0.03]"
            aria-hidden
            style={{
              backgroundImage:
                "linear-gradient(to right, currentColor 1px, transparent 1px), linear-gradient(to bottom, currentColor 1px, transparent 1px)",
              backgroundSize: "64px 64px",
            }}
          />
          {/* Ambient glow */}
          <div className="pointer-events-none absolute -top-40 left-1/4 size-[36rem] rounded-full bg-primary/8 blur-[140px]" />
          <div className="pointer-events-none absolute -bottom-32 right-1/3 size-96 rounded-full bg-primary/6 blur-[120px]" />

          <div className="relative mx-auto w-full px-6 pb-20 pt-20 sm:px-10 sm:pb-28 sm:pt-28 lg:px-16 lg:pb-36 lg:pt-36 xl:px-24">
            <div className="mx-auto max-w-4xl space-y-8 text-center">
              <p className="inline-flex items-center gap-2 font-mono text-xs font-medium tracking-widest text-primary uppercase">
                <span
                  className="inline-flex size-2 rounded-full bg-primary shadow-[0_0_16px_var(--primary)] animate-pulse"
                  aria-hidden
                />
                By Salanium Technologies
              </p>
              <h1 className="text-5xl font-semibold tracking-tight text-balance sm:text-6xl lg:text-7xl xl:text-8xl">
                Run your hotspot business
                <span className="text-primary"> on autopilot.</span>
              </h1>
              <p className="mx-auto max-w-2xl text-lg leading-relaxed text-muted-foreground text-pretty sm:text-xl">
                <strong className="text-foreground">Syntropy</strong> turns your
                MikroTik routers into a revenue machine. Customers pay, get
                WiFi access instantly, and you see every naira in your dashboard —
                no manual work, no revenue leakage.
              </p>
              <div className="flex flex-col items-center justify-center gap-3 sm:flex-row">
                <Link
                  href="/admin"
                  className={cn(
                    buttonVariants({ size: "lg" }),
                    "min-h-12 cursor-pointer gap-2 px-8 text-sm",
                  )}
                >
                  Start selling WiFi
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
            </div>

            {/* Metrics strip */}
            <div className="mx-auto mt-16 grid max-w-4xl grid-cols-2 sm:mt-20 sm:grid-cols-4">
              {metrics.map((stat) => (
                <div
                  key={stat.label}
                  className="flex flex-col items-center gap-1 px-4 py-6"
                >
                  <span className="font-mono text-3xl font-bold tracking-tight text-primary sm:text-4xl">
                    {stat.value}
                  </span>
                  <span className="text-xs tracking-wide text-muted-foreground">
                    {stat.label}
                  </span>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ═══════════ PROBLEM ═══════════ */}
        <section className="border-t border-border/50 py-20 sm:py-28">
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="grid gap-12 lg:grid-cols-2 lg:items-start lg:gap-20">
              <div>
                <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  Sound familiar?
                </p>
                <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                  Running a hotspot business shouldn't be this hard.
                </h2>
                <p className="mt-4 text-lg text-muted-foreground">
                  Most WiFi operators in Nigeria are stuck with manual processes
                  that leak money, waste time, and don't scale. If any of these
                  sound like your day-to-day — <strong className="text-foreground">Syntropy fixes all of them.</strong>
                </p>
              </div>
              <ul className="space-y-4">
                {operatorProblems.map((problem) => (
                  <li key={problem} className="flex items-start gap-3">
                    <span className="mt-1.5 inline-flex size-2 shrink-0 rounded-full bg-destructive/60" />
                    <span className="text-[15px] leading-relaxed text-foreground/80">
                      {problem}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </section>

        {/* ═══════════ WHAT SYNTROPY DOES ═══════════ */}
        <section
          id="features"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Everything you need
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                One platform to sell, manage, and grow
                your WiFi business.
              </h2>
              <p className="mt-4 text-lg text-muted-foreground">
                Syntropy replaces your voucher books, payment spreadsheets,
                and router-by-router management with a single automated system.
              </p>
            </div>
            <div className="mt-14 grid gap-x-12 gap-y-14 sm:grid-cols-2 lg:grid-cols-3">
              {benefits.map((item) => (
                <div key={item.title} className="group">
                  <div className="mb-4 inline-flex size-12 items-center justify-center rounded-xl bg-primary/10 transition-colors duration-300 group-hover:bg-primary/20">
                    <item.icon
                      className="size-6 text-primary transition-transform duration-300 group-hover:scale-110"
                      aria-hidden
                    />
                  </div>
                  <h3 className="text-lg font-semibold tracking-tight">
                    {item.title}
                  </h3>
                  <p className="mt-2 leading-relaxed text-muted-foreground">
                    {item.desc}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ═══════════ HOW IT WORKS ═══════════ */}
        <section
          id="how"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Get started in minutes
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Three steps to automated WiFi sales.
              </h2>
            </div>
            <div className="mt-14 grid gap-12 md:grid-cols-3 lg:gap-16">
              {steps.map((s, i) => (
                <div key={s.n} className="relative">
                  {/* Connector line on desktop */}
                  {i < steps.length - 1 && (
                    <div className="pointer-events-none absolute right-0 top-8 hidden h-px w-full translate-x-1/2 bg-gradient-to-r from-primary/30 to-transparent md:block" />
                  )}
                  <p className="font-mono text-5xl font-bold tracking-tight text-primary/20 lg:text-6xl">
                    {s.n}
                  </p>
                  <h3 className="mt-3 text-xl font-semibold tracking-tight lg:text-2xl">
                    {s.title}
                  </h3>
                  <p className="mt-3 leading-relaxed text-muted-foreground">
                    {s.body}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ═══════════ CAPTIVE PORTAL SHOWCASE ═══════════ */}
        <section className="border-t border-border/50 py-20 sm:py-28">
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="grid gap-12 lg:grid-cols-2 lg:items-center lg:gap-20">
              <div>
                <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  The customer experience
                </p>
                <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                  Your customers connect, pay, and browse — in seconds.
                </h2>
                <p className="mt-4 text-lg text-muted-foreground">
                  When someone joins your WiFi, Syntropy shows them your branded
                  captive portal. They pick a package, pay with their phone,
                  and they're online. No codes to type, no waiting for your approval.
                </p>
                <ul className="mt-8 space-y-3">
                  {[
                    "Branded captive portal for each site",
                    "Card, USSD, and bank transfer supported",
                    "Automatic speed limits and session duration",
                    "Session restore if they reconnect or change device",
                    "Hotspot WiFi and PPPoE broadband from one platform",
                  ].map((item) => (
                    <li key={item} className="flex items-center gap-3 text-[15px]">
                      <CheckCircle2 className="size-4 shrink-0 text-primary" aria-hidden />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>

              {/* Visual — payment flow */}
              <div className="relative">
                <div className="space-y-3">
                  {[
                    { icon: Globe, label: "Customer joins WiFi", detail: "Captive portal loads automatically", accent: false },
                    { icon: Smartphone, label: "Picks a package", detail: "₦200/hr · ₦500/day · ₦2,000/week", accent: false },
                    { icon: CreditCard, label: "Pays via Paystack", detail: "Card, USSD, or bank transfer", accent: false },
                    { icon: Zap, label: "Online in seconds", detail: "Syntropy provisions access automatically", accent: true },
                    { icon: Banknote, label: "Revenue in your account", detail: "Direct to your Paystack balance", accent: true },
                  ].map((step, i) => (
                    <div
                      key={step.label}
                      className={cn(
                        "flex items-center gap-4 rounded-xl px-5 py-4 transition-colors",
                        step.accent
                          ? "bg-primary/10"
                          : "bg-muted/40",
                      )}
                    >
                      <div className={cn(
                        "flex size-10 shrink-0 items-center justify-center rounded-lg",
                        step.accent ? "bg-primary/20" : "bg-background",
                      )}>
                        <step.icon className={cn("size-5", step.accent ? "text-primary" : "text-muted-foreground")} aria-hidden />
                      </div>
                      <div className="min-w-0 flex-1">
                        <p className="font-medium text-sm">{step.label}</p>
                        <p className="text-xs text-muted-foreground">{step.detail}</p>
                      </div>
                      {i < 4 && (
                        <Timer className="size-3.5 shrink-0 text-muted-foreground/40" aria-hidden />
                      )}
                      {i === 4 && (
                        <CheckCircle2 className="size-4 shrink-0 text-primary" aria-hidden />
                      )}
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* ═══════════ AGENT / VOUCHER ═══════════ */}
        <section className="border-t border-border/50 py-20 sm:py-28">
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="grid gap-12 lg:grid-cols-2 lg:items-center lg:gap-20">
              <div className="order-2 lg:order-1">
                <div className="grid grid-cols-2 gap-3">
                  {[
                    { label: "Agent wallet", value: "₦45,000", sub: "Prepaid balance" },
                    { label: "Vouchers issued", value: "127", sub: "This week" },
                    { label: "Revenue", value: "₦89,400", sub: "Agent sales" },
                    { label: "Commission", value: "₦4,470", sub: "5% earned" },
                  ].map((card) => (
                    <div key={card.label} className="rounded-xl bg-muted/40 px-5 py-4">
                      <p className="text-xs text-muted-foreground">{card.label}</p>
                      <p className="mt-1 font-mono text-xl font-bold tracking-tight text-foreground">
                        {card.value}
                      </p>
                      <p className="text-xs text-muted-foreground/70">{card.sub}</p>
                    </div>
                  ))}
                </div>
              </div>
              <div className="order-1 lg:order-2">
                <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                  Sell through agents
                </p>
                <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                  Give your agents a POS — not a headache.
                </h2>
                <p className="mt-4 text-lg text-muted-foreground">
                  Agents sell voucher codes from prepaid wallets. They can't overspend,
                  every sale is tracked, and you see commissions in real-time. Print
                  receipts via Bluetooth thermal printers or download PDF grids.
                </p>
                <ul className="mt-8 space-y-3">
                  {[
                    "Prepaid wallets — agents can never go negative",
                    "Batch voucher generation with one click",
                    "Bluetooth thermal printer support",
                    "Full audit trail for every transaction",
                  ].map((item) => (
                    <li key={item} className="flex items-center gap-3 text-[15px]">
                      <CheckCircle2 className="size-4 shrink-0 text-primary" aria-hidden />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          </div>
        </section>

        {/* ═══════════ TRUST / WHY SYNTROPY ═══════════ */}
        <section
          id="why"
          className="scroll-mt-20 border-t border-border/50 py-20 sm:py-28"
        >
          <div className="mx-auto w-full px-6 sm:px-10 lg:px-16 xl:px-24">
            <div className="max-w-2xl">
              <p className="font-mono text-xs font-medium tracking-widest text-primary uppercase">
                Why operators choose Syntropy
              </p>
              <h2 className="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
                Built for the way Nigerian
                hotspot businesses actually work.
              </h2>
            </div>
            <div className="mt-14 grid gap-12 sm:grid-cols-2 lg:grid-cols-4">
              {[
                {
                  icon: Radio,
                  title: "Works with MikroTik",
                  desc: "RADIUS and RouterOS API — the routers you already own.",
                },
                {
                  icon: CreditCard,
                  title: "Paystack built-in",
                  desc: "Your own Paystack keys. Card, USSD, and bank transfer out of the box.",
                },
                {
                  icon: Router,
                  title: "CGNAT? No problem",
                  desc: "WireGuard tunnels reach routers behind 5G, Starlink, or fibre NAT.",
                },
                {
                  icon: ShieldCheck,
                  title: "Zero revenue leakage",
                  desc: "Every naira is tracked. Integer precision accounting — no rounding errors, ever.",
                },
              ].map((t) => (
                <div key={t.title}>
                  <div className="mb-3 flex size-10 items-center justify-center rounded-lg bg-primary/10">
                    <t.icon className="size-5 text-primary" aria-hidden />
                  </div>
                  <p className="font-semibold tracking-tight">{t.title}</p>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {t.desc}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* ═══════════ CTA ═══════════ */}
        <section className="relative overflow-hidden border-t border-border/50 py-24 sm:py-32">
          {/* Background glow */}
          <div
            className="pointer-events-none absolute inset-0"
            aria-hidden
            style={{
              backgroundImage:
                "radial-gradient(ellipse 60% 50% at 50% 100%, color-mix(in oklab, var(--primary) 15%, transparent), transparent)",
            }}
          />
          <div className="relative mx-auto w-full px-6 text-center sm:px-10 lg:px-16 xl:px-24">
            <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">
              Ready to automate your hotspot business?
            </h2>
            <p className="mx-auto mt-4 max-w-xl text-lg text-muted-foreground">
              Join the operators using <strong className="text-foreground">Syntropy</strong> to
              sell WiFi, manage fleets, and track every naira — without the manual work.
            </p>
            <div className="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
              <Link
                href="/admin"
                className={cn(
                  buttonVariants({ size: "lg" }),
                  "min-h-12 min-w-[11rem] cursor-pointer justify-center gap-2 px-8 text-sm",
                )}
              >
                Get started free
                <ArrowRight className="size-4" aria-hidden />
              </Link>
              <Link
                href="/agent"
                className={cn(
                  buttonVariants({ size: "lg", variant: "outline" }),
                  "min-h-12 min-w-[11rem] cursor-pointer justify-center px-8 text-sm",
                )}
              >
                Agent desk
              </Link>
            </div>
          </div>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}
