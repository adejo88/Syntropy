# Page override: Landing (`/`)

Overrides MASTER for marketing only where noted.

## Goals

Convert WISP / hotspot operators to create an org; communicate suite + BYOK trust; mirror best-in-class WiFi-as-a-service **page structure** (hero → capabilities → why → solutions → steps → models → CTA) without copying competitor colors or brand.

## Layout

- Full dark void background (design system)
- Full-bleed sections with `px-6 sm:px-10 lg:px-16 xl:px-24`
- Hero: two-column on large screens (copy + product snapshot)
- Capability groups: 5 domains × 4 cards
- Prefer sharp / low-radius borders to match Pulse admin

## Section order (canonical)

1. Sticky nav  
2. Hero (revenue stream + bullets + stack + Pulse snapshot + metric strip)  
3. Platform capabilities (Network · Auth · Billing · Portal · Ops)  
4. Why Syntropy (Nigeria / CGNAT / BYOK)  
5. Solutions (café, hotel, campus, WISP)  
6. How it works (4 steps)  
7. Suite (Core, Edge, Gate, Radius, Ledger, Pulse)  
8. Engagement models (software / multi-site / agent)  
9. CTA band  
10. Footer  

## CTA

| Priority | Label | Target |
|----------|-------|--------|
| Primary | Start free setup / Create organization | `/get-started` |
| Secondary | Operator sign in | `/login` |
| Tertiary | See how it works | `#how` |

## Copy constraints

- Lead with **Turn your WiFi into a revenue stream** + tagline **Order in the network.**
- Name suite products exactly: Core, Edge, Gate, Radius, Ledger, Pulse
- Nigeria-first payments: Paystack, Monnify, OPay — BYOK
- Hardware stack: MikroTik, FreeRADIUS, WireGuard
- Parent: Salanium Technologies in footer / subtle hero eyebrow only
- **Avoid:** competitor brand names, East-Africa-only MoMo as primary, AI purple gradients

## Components

Use shadcn `Button`, `Badge`, `Separator`, `Sheet` (mobile nav). Lucide icons only.
