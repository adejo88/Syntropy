import assert from "node:assert/strict";
import { test } from "node:test";

import {
  isHardened,
  handshakeFresh,
  isStuck,
  stageLabel,
  stageRank,
  stageViewState,
} from "./provisioning.ts";

test("stageRank orders the onboarding journey", () => {
  assert.ok(stageRank("seeding") < stageRank("enrolled"));
  assert.ok(stageRank("enrolled") < stageRank("hardened"));
  assert.ok(stageRank("hardened") < stageRank("managed"));
  assert.equal(stageRank(""), 0);
  assert.equal(stageRank("failed"), 0, "failed ranks lowest so it never gates UI");
  assert.equal(stageRank(undefined), 0);
});

test("stageLabel covers every stage with a human name", () => {
  assert.equal(stageLabel("seeding"), "Seed issued");
  assert.equal(stageLabel("enrolled"), "Enrolled");
  assert.equal(stageLabel("hardened"), "Hardened");
  assert.equal(stageLabel("managed"), "Managed");
  assert.equal(stageLabel("failed"), "Failed");
  assert.equal(stageLabel(""), "Not started");
  assert.equal(stageLabel("bogus"), "Not started");
});

test("isStuck: no telemetry or stale telemetry", () => {
  const now = Date.parse("2026-10-06T12:00:00Z");
  assert.equal(isStuck(undefined, now), true);
  assert.equal(isStuck("2026-10-06T11:30:00Z", now), true, "30m old is stuck");
  assert.equal(isStuck("2026-10-06T11:55:00Z", now), false, "5m old is fresh");
  assert.equal(isStuck("not-a-date", now), true);
});

test("handshakeFresh gates management actions on a fresh handshake", () => {
  const now = Date.parse("2026-10-06T12:00:00Z");
  assert.equal(handshakeFresh("2026-10-06T11:59:00Z", now), true);
  assert.equal(handshakeFresh("2026-10-06T11:00:00Z", now), false);
  assert.equal(handshakeFresh(undefined, now), false);
});

test("stageViewState collapses status into badge state", () => {
  const now = Date.parse("2026-10-06T12:00:00Z");
  const fresh = stageViewState(
    { provision_stage: "enrolled", telemetry_at: "2026-10-06T11:58:00Z" },
    now,
  );
  assert.deepEqual(fresh, { stage: "enrolled", stuck: false });
  const stale = stageViewState(
    { provision_stage: "seeding", telemetry_at: "2026-10-06T10:00:00Z" },
    now,
  );
  assert.deepEqual(stale, { stage: "seeding", stuck: true });
  const none = stageViewState(undefined, now);
  assert.deepEqual(none, { stage: "", stuck: true });
});

test("isHardened counts hardened and managed, not earlier stages", () => {
  assert.equal(isHardened("hardened"), true);
  assert.equal(isHardened("managed"), true);
  assert.equal(isHardened("enrolled"), false);
  assert.equal(isHardened("failed"), false);
  assert.equal(isHardened(undefined), false);
});
