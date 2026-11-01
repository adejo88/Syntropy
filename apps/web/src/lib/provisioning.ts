// EN-25/27: provisioning-stage helpers shared by the bootstrap dialog, the
// stage badge and the fleet card. Pure functions — covered by
// provisioning.test.ts.

import type { ProvisionStage, RouterStatus } from "./api";

export const STAGE_ORDER: ProvisionStage[] = [
  "",
  "seeding",
  "enrolled",
  "hardened",
  "managed",
];

export const STAGE_LABELS: Record<ProvisionStage, string> = {
  "": "Not started",
  seeding: "Seed issued",
  enrolled: "Enrolled",
  hardened: "Hardened",
  managed: "Managed",
  failed: "Failed",
};

/** Rank of a stage; unknown/failed values rank lowest so they never gate UI. */
export function stageRank(stage: ProvisionStage | string | undefined): number {
  const i = STAGE_ORDER.indexOf((stage ?? "") as ProvisionStage);
  return i < 0 ? 0 : i;
}

/** True once hardening converged; later stages (managed) still count. */
export function isHardened(stage: ProvisionStage | string | undefined): boolean {
  return stageRank(stage) >= stageRank("hardened");
}

export function stageLabel(stage: ProvisionStage | string | undefined): string {
  return STAGE_LABELS[(stage ?? "") as ProvisionStage] ?? STAGE_LABELS[""];
}

/** A router is "stuck" when its last telemetry is older than staleLimitMs. */
export function isStuck(
  telemetryAt: string | null | undefined,
  now: number,
  staleLimitMs = 10 * 60 * 1000,
): boolean {
  if (!telemetryAt) return true;
  const t = Date.parse(telemetryAt);
  if (Number.isNaN(t)) return true;
  return now - t > staleLimitMs;
}

/** True when the tunnel handshake is fresh enough to trust for management actions. */
export function handshakeFresh(
  lastHandshakeAt: string | null | undefined,
  now: number,
  freshLimitMs = 3 * 60 * 1000,
): boolean {
  if (!lastHandshakeAt) return false;
  const t = Date.parse(lastHandshakeAt);
  if (Number.isNaN(t)) return false;
  return now - t <= freshLimitMs;
}

/** Stage + staleness collapsed into the badge's display state. */
export function stageViewState(
  status: Pick<RouterStatus, "provision_stage" | "telemetry_at"> | undefined,
  now: number,
): { stage: ProvisionStage; stuck: boolean } {
  const stage = (status?.provision_stage ?? "") as ProvisionStage;
  return { stage, stuck: isStuck(status?.telemetry_at, now) };
}
