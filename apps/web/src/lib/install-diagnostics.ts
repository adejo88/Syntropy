// P3 (onboarding-ux-redesign §3, failure states): classify an install into
// one of the four failure shapes (or ok) from observable state alone. Pure —
// the recovery card is a pure render of this verdict.

export type InstallDiagnosis =
  | { kind: "ok" }
  | { kind: "enroll-rejected"; detail: string }
  | { kind: "hub-peer"; detail: string }
  | { kind: "token-expired" }
  | { kind: "stuck-seeding"; detail: string };

/** Stuck = no telemetry for 10 minutes while still pre-enrolled. */
const STUCK_MS = 10 * 60 * 1000;

export function diagnoseInstall(input: {
  stage?: string | null;
  stageDetail?: string | null;
  online?: boolean;
  /** Token expiry (ISO) when the current artifact is a seed. */
  tokenExpiresAt?: string | null;
  telemetryAt?: string | null;
  now: number;
}): InstallDiagnosis {
  const detail = (input.stageDetail ?? "").trim();

  // Backend-reported failure beats every heuristic.
  if (/hub peer|peer registration/i.test(detail)) {
    return { kind: "hub-peer", detail };
  }
  if (/reject/i.test(detail) || input.stage === "failed") {
    return { kind: "enroll-rejected", detail: detail || "enrollment rejected" };
  }

  // Token expiry only matters pre-online: after the tunnel is up the seed
  // already did its job and the token is spent by definition.
  if (!input.online && input.tokenExpiresAt) {
    const t = Date.parse(input.tokenExpiresAt);
    if (!Number.isNaN(t) && input.now > t) return { kind: "token-expired" };
  }

  const stage = input.stage ?? "";
  if ((stage === "" || stage === "seeding") && !input.online) {
    if (!input.telemetryAt) {
      return { kind: "stuck-seeding", detail: "no telemetry received yet" };
    }
    const t = Date.parse(input.telemetryAt);
    if (!Number.isNaN(t) && input.now - t > STUCK_MS) {
      return {
        kind: "stuck-seeding",
        detail: `last telemetry ${Math.round((input.now - t) / 60000)}m ago`,
      };
    }
  }

  return { kind: "ok" };
}

/** Ordered checks for the stuck-seeding card / recovery drawer (B5). */
export const STUCK_CHECKS: { n: number; label: string; command?: string }[] = [
  { n: 1, label: "WAN link light on the internet port (ether1 by default)" },
  { n: 2, label: "The install command was pasted completely and ran", command: "/log print where message~\"SYNTROPY\"" },
  { n: 3, label: "DNS resolves from the router", command: ":resolve syntropy.com.ng" },
  { n: 4, label: "WireGuard peer state on the router", command: "/interface wireguard peers print" },
];
