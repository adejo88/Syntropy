import assert from "node:assert/strict";
import { test } from "node:test";

import { diagnoseInstall, STUCK_CHECKS } from "./install-diagnostics.ts";

const NOW = Date.parse("2026-10-06T12:00:00Z");
const fresh = new Date(NOW - 5000).toISOString();
const old10m = new Date(NOW - 11 * 60 * 1000).toISOString();

test("ok when enrolled/online with no failure detail", () => {
  assert.deepEqual(
    diagnoseInstall({ stage: "enrolled", online: true, now: NOW }),
    { kind: "ok" },
  );
  assert.deepEqual(
    diagnoseInstall({ stage: "hardened", telemetryAt: old10m, online: true, now: NOW }),
    { kind: "ok" },
  );
});

test("stage_detail mentioning hub peer wins", () => {
  const d = diagnoseInstall({
    stage: "enrolled",
    stageDetail: "hub peer registration failed",
    online: true,
    now: NOW,
  });
  assert.equal(d.kind, "hub-peer");
});

test("failed stage or reject detail → enroll-rejected", () => {
  assert.equal(
    diagnoseInstall({ stage: "failed", stageDetail: "ENROLL_REJECTED", now: NOW }).kind,
    "enroll-rejected",
  );
  assert.equal(
    diagnoseInstall({ stage: "seeding", stageDetail: "enrollment rejected: router mismatch", now: NOW }).kind,
    "enroll-rejected",
  );
});

test("expired token pre-online → token-expired; ignored once online", () => {
  const expired = new Date(NOW - 1000).toISOString();
  assert.equal(
    diagnoseInstall({ stage: "seeding", tokenExpiresAt: expired, now: NOW }).kind,
    "token-expired",
  );
  assert.equal(
    diagnoseInstall({ stage: "seeding", tokenExpiresAt: expired, online: true, now: NOW }).kind,
    "ok",
  );
});

test("stuck seeding: no telemetry or >10m old, only pre-online", () => {
  const noTel = diagnoseInstall({ stage: "seeding", now: NOW });
  assert.equal(noTel.kind, "stuck-seeding");
  const stale = diagnoseInstall({ stage: "seeding", telemetryAt: old10m, now: NOW });
  assert.equal(stale.kind, "stuck-seeding");
  if (stale.kind === "stuck-seeding") assert.match(stale.detail, /11m ago/);
  const recent = diagnoseInstall({ stage: "seeding", telemetryAt: fresh, now: NOW });
  assert.equal(recent.kind, "ok", "recent telemetry means still working, not stuck");
});

test("stuck checks carry copyable runbook commands", () => {
  assert.ok(STUCK_CHECKS.some((c) => c.command?.includes("SYNTROPY")));
});
