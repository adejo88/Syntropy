/**
 * Portal funnel telemetry — stub transport (spec §7, open question 4:
 * stub logger first; promote to POST /v1/portal/events only if redeem
 * timing can't be derived from existing API logs).
 */
export type PortalEventName =
  | "voucher_screen_view"
  | "redeem_attempt"
  | "redeem_success"
  | "nav_to_buy"
  | "plan_selected"
  | "step2_completed"
  | "intent_confirmed"
  | "activation_timeout"
  | "activation_ready"
  | "connect_tapped"
  | "autoconnect_cancelled"
  | "online_confirmed";

export function trackPortalEvent(
  event: PortalEventName,
  props: Record<string, unknown> = {},
): void {
  if (typeof window === "undefined") return;
  if (process.env.NODE_ENV !== "production") {
    console.debug(`[portal] ${event}`, props);
  }
}
