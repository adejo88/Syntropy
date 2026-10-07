// UI-10: the router action safety framework. Every management action on the
// router detail page is classified (B/C/D) and gated in ONE place — the
// panel renders from this table, so a new action cannot quietly skip the
// confirmation/gating contract. Pure functions: covered by
// router-actions.test.ts.

export type RouterSafetyClass = "B" | "C" | "D";

export type RouterActionId =
  | "reboot"
  | "hardening"
  | "metrics"
  | "tether"
  | "disable"
  | "enable"
  | "delete";

export type RouterActionContext = {
  online: boolean;
  /** Fresh tunnel handshake (ISO) — required for anything pushed over WG. */
  lastHandshakeAt?: string | null;
  telemetryAt?: string | null;
  disabled?: boolean;
  now?: number;
};

export type RouterAction = {
  id: RouterActionId;
  label: string;
  /** Class B: recoverable config. C: impactful (guests/uptime). D: dangerous. */
  safetyClass: RouterSafetyClass;
  /** One-sentence consequence shown in the confirmation. */
  impact: string;
  /** Pushed over the WireGuard tunnel? (falls back to a copyable script). */
  requiresTunnel: boolean;
  /** Confirmation style: C = impact dialog, D = type-the-name dialog. */
  confirm: "impact" | "typed" | "none";
};

export const ROUTER_ACTIONS: Record<RouterActionId, RouterAction> = {
  reboot: {
    id: "reboot",
    label: "Reboot router",
    safetyClass: "C",
    impact:
      "The router restarts and every connected guest loses internet for roughly a minute. Config is kept — this is not a factory reset.",
    requiresTunnel: true,
    confirm: "impact",
  },
  hardening: {
    id: "hardening",
    label: "Re-push hardening pack",
    safetyClass: "C",
    impact:
      "Re-applies the hardening pack (firewall, service scoping, side-channel lockdown). Brief management-plane flaps are possible; guest traffic continues.",
    requiresTunnel: true,
    confirm: "impact",
  },
  metrics: {
    id: "metrics",
    label: "Enable live metrics",
    safetyClass: "C",
    impact:
      "Installs the 60-second telemetry beacon on the router. No guest impact; the beacon runs over the management tunnel.",
    requiresTunnel: true,
    confirm: "impact",
  },
  tether: {
    id: "tether",
    label: "Enable anti-tethering",
    safetyClass: "C",
    impact:
      "Turns on the TTL-based tethering block. Phones sharing their connection stop working; normal devices are unaffected.",
    requiresTunnel: true,
    confirm: "impact",
  },
  disable: {
    id: "disable",
    label: "Disable router",
    safetyClass: "B",
    impact:
      "Hides the captive portal for this NAS and pauses new sales. Existing sessions finish. Fully reversible with Enable.",
    requiresTunnel: false,
    confirm: "none",
  },
  enable: {
    id: "enable",
    label: "Enable router",
    safetyClass: "B",
    impact: "Puts the captive portal back in service for this NAS.",
    requiresTunnel: false,
    confirm: "none",
  },
  delete: {
    id: "delete",
    label: "Delete router",
    safetyClass: "D",
    impact:
      "Permanently removes the router record. Fails if the NAS has sales or access history — disable it instead in that case.",
    requiresTunnel: false,
    confirm: "typed",
  },
};

/** Tunnel considered fresh for pushes: handshake within 3 minutes (hub parity). */
export function tunnelFresh(
  lastHandshakeAt: string | null | undefined,
  now: number,
  limitMs = 3 * 60 * 1000,
): boolean {
  if (!lastHandshakeAt) return false;
  const t = Date.parse(lastHandshakeAt);
  return !Number.isNaN(t) && now - t <= limitMs;
}

export type ActionGate = {
  allowed: boolean;
  /** Human reason when not allowed — rendered as the disabled tooltip. */
  reason?: string;
};

/**
 * The single gate every action passes through before its button enables.
 * Class C/D pushes need a fresh tunnel (RB-plan rule 2.2: never cut or stress
 * management without a proven path back); lifecycle flags are hub-side and
 * need nothing.
 */
export function actionGate(
  action: RouterAction,
  ctx: RouterActionContext,
): ActionGate {
  const now = ctx.now ?? Date.now();
  if (ctx.disabled && action.id !== "enable") {
    return { allowed: false, reason: "Router is disabled — enable it first" };
  }
  if (!action.requiresTunnel) return { allowed: true };
  if (!ctx.online) {
    return {
      allowed: false,
      reason:
        "Tunnel is down — apply is unavailable. Use the script fallback (copy into RouterOS).",
    };
  }
  if (!tunnelFresh(ctx.lastHandshakeAt, now)) {
    return {
      allowed: false,
      reason: "No fresh tunnel handshake — wait for the router to check in.",
    };
  }
  return { allowed: true };
}
