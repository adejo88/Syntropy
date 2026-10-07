import assert from "node:assert/strict";
import { test } from "node:test";

import {
  ROUTER_ACTIONS,
  actionGate,
  tunnelFresh,
  type RouterActionContext,
} from "./router-actions.ts";

const NOW = Date.parse("2026-10-06T12:00:00Z");
const base: RouterActionContext = {
  online: true,
  lastHandshakeAt: "2026-10-06T11:59:00Z",
  now: NOW,
};

test("every action declares label, impact, class and confirmation style", () => {
  for (const action of Object.values(ROUTER_ACTIONS)) {
    assert.ok(action.label.length > 3, `${action.id} label`);
    assert.ok(action.impact.length > 20, `${action.id} impact statement`);
    assert.ok(["B", "C", "D"].includes(action.safetyClass));
    assert.ok(
      action.safetyClass === "B" ? action.confirm === "none" : true,
      "class B actions are direct",
    );
    assert.ok(
      action.safetyClass === "D" ? action.confirm === "typed" : true,
      "class D requires typed confirmation",
    );
  }
});

test("tunnelFresh: 3-minute window", () => {
  assert.equal(tunnelFresh("2026-10-06T11:59:00Z", NOW), true);
  assert.equal(tunnelFresh("2026-10-06T11:30:00Z", NOW), false);
  assert.equal(tunnelFresh(undefined, NOW), false);
  assert.equal(tunnelFresh("garbage", NOW), false);
});

test("gates: class C pushes require online + fresh handshake", () => {
  const gate = actionGate(ROUTER_ACTIONS.reboot, base);
  assert.deepEqual(gate, { allowed: true });

  const offline = actionGate(ROUTER_ACTIONS.reboot, { ...base, online: false });
  assert.equal(offline.allowed, false);
  assert.match(offline.reason ?? "", /script fallback/);

  const staleHandshake = actionGate(ROUTER_ACTIONS.reboot, {
    ...base,
    lastHandshakeAt: "2026-10-06T11:00:00Z",
  });
  assert.equal(staleHandshake.allowed, false);
  assert.match(staleHandshake.reason ?? "", /handshake/);
});

test("gates: lifecycle flags need no tunnel", () => {
  assert.equal(actionGate(ROUTER_ACTIONS.disable, { ...base, online: false }).allowed, true);
  assert.equal(actionGate(ROUTER_ACTIONS.enable, { online: false, now: NOW }).allowed, true);
});

test("gates: a disabled router blocks everything except enable", () => {
  const ctx: RouterActionContext = { ...base, disabled: true };
  assert.equal(actionGate(ROUTER_ACTIONS.disable, ctx).allowed, false);
  assert.equal(actionGate(ROUTER_ACTIONS.reboot, ctx).allowed, false);
  assert.equal(actionGate(ROUTER_ACTIONS.enable, ctx).allowed, true);
});

test("delete is class D with typed confirmation and needs no tunnel", () => {
  const del = ROUTER_ACTIONS.delete;
  assert.equal(del.safetyClass, "D");
  assert.equal(del.confirm, "typed");
  assert.equal(del.requiresTunnel, false);
  assert.equal(actionGate(del, { ...base, online: false }).allowed, true);
});
