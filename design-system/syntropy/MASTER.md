# Design System Master File — Syntropy

> **LOGIC:** When building a specific page, first check `design-system/syntropy/pages/[page-name].md`.  
> If that file exists, its rules **override** this Master file.  
> Brand authority: `docs/brand/syntropy-brand-identity.md` + ADR-0001.  
> UI method: UI/UX Pro Max (Enterprise Gateway + Soft UI Evolution), **brand colors win over generic AI purple**.

---

**Project:** Syntropy (Salanium Technologies)  
**Generated / locked:** 2026-08-04  
**Category:** B2B network commerce / infrastructure SaaS  
**Design Dials:** Variance 5/10 | Motion 4/10 | Density 5/10  

---

## Global Rules

### Brand voice

- Tagline: **Order in the network.**
- One-liner: unified control plane for edge hardware, RADIUS, and payments.
- Tone: precise, calm, infrastructure-grade (Vercel / Stripe / Datadog).
- **Avoid:** playful UI, AI purple/pink gradients, emoji as icons, consumer “Fi” slang.

### Color Palette (dark-first)

| Role | Hex | CSS Variable |
|------|-----|--------------|
| Background (void) | `#070A0F` | `--background` |
| Card / panel (deep space) | `#0B1220` | `--card` |
| Foreground (stark) | `#F4F7FA` | `--foreground` |
| Muted text (silver) | `#94A3B8` | `--muted-foreground` |
| Border | `#1E293B` | `--border` |
| Primary / CTA (electric cyan) | `#22D3EE` | `--primary` |
| On primary | `#070A0F` | `--primary-foreground` |
| Secondary (deep space blue) | `#1E3A5F` | `--secondary` |
| Success (neon mint) | `#34D399` | `--success` |
| Destructive | `#F87171` | `--destructive` |
| Ring / focus | `#22D3EE` | `--ring` |

**Light mode (optional marketing invert):** background `#F8FAFC`, foreground `#020617`, primary `#0891B2` (AA on white).

### Typography

| Role | Font | Load |
|------|------|------|
| UI / headings | Geist Sans | `next/font` only |
| Code / data / IDs | Geist Mono or JetBrains Mono | `next/font` only |

- Base **16px**, line-height **1.5**
- Never external Google Fonts `<link>` (CLS)

### Spacing (density 5)

| Token | Value |
|-------|-------|
| `--space-xs` | 4px |
| `--space-sm` | 8px |
| `--space-md` | 16px |
| `--space-lg` | 24px |
| `--space-xl` | 32px |
| `--space-2xl` | 48px |
| `--space-3xl` | 64px |

### Motion

- 150–300ms ease-out on hover/focus
- Optional landing stagger only if `prefers-reduced-motion: no-preference`
- No bounce on tables/admin; no width/height animations

### Icons

- **Lucide** SVG only — never emoji icons
- Min touch target **44×44px**, **8px+** spacing between controls

---

## Product surfaces

| Surface | Route | Priority UX |
|---------|-------|-------------|
| Marketing | `/` | Conversion, suite education, trust (BYOK) |
| Gate | `/p/[slug]` | Mobile captive, packages, pay, credentials once |
| Pulse / Admin | `/admin` | Auth, P&L, ops calm density |
| Agent | `/agent` | PIN login, vouchers, print |

### Landing section order

1. Sticky nav  
2. Hero (mission + dual CTA)  
3. Problem (fragmented network)  
4. Suite grid (6 products)  
5. How it works (3 steps)  
6. Trust (BYOK, RADIUS-first)  
7. CTA band  
8. Footer  

### Anti-patterns

- Mixing flat + skeuomorphic randomly  
- Placeholder-only form labels  
- Hover-only interactions  
- Horizontal scroll on mobile  
- Gray-on-gray text  

---

## Pre-delivery checklist

- [ ] Contrast ≥ 4.5:1 body text  
- [ ] Visible focus rings  
- [ ] `cursor-pointer` on clickables  
- [ ] Reduced-motion respected  
- [ ] Responsive: 375 / 768 / 1024 / 1440  
- [ ] Loading / empty / error states on data views  
- [ ] Secrets monospace; never logged in UI console  

---

## Implementation plan

See: `docs/implementation/2026-08-04-web-ui-ux-plan.md`
