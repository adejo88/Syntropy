import assert from "node:assert/strict";
import test from "node:test";
import { sessionStateLabel, usageIsKnown } from "./session-state.ts";

test("delayed accounting is not reported as idle or disconnected", () => {
  assert.equal(sessionStateLabel("accounting_delayed", false), "Accounting delayed");
});

test("a valid plan without an open session is plan active, not idle", () => {
  assert.equal(sessionStateLabel("plan_active", false), "Plan active");
});

test("unknown telemetry is explicit", () => {
  assert.equal(sessionStateLabel("unknown", false), "Connection unknown");
});

test("fresh accounting renders online", () => {
  assert.equal(sessionStateLabel("online", true), "Online");
});

test("unavailable usage is not treated as zero", () => {
  assert.equal(usageIsKnown("unavailable", 0), false);
  assert.equal(usageIsKnown("final", 0), true);
  assert.equal(usageIsKnown(undefined, 0), true);
  assert.equal(usageIsKnown(undefined, undefined), false);
});
