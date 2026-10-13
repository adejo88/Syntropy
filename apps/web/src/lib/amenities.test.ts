import assert from "node:assert/strict";
import { test } from "node:test";
import { portalTabs } from "./amenities.ts";

test("portalTabs hides buy-plan when online payment is off", () => {
  assert.deepEqual(portalTabs({ enable_online_payment: false }), {
    showPlans: false,
    defaultTab: "voucher",
  });
  assert.deepEqual(portalTabs({ enable_online_payment: true, default_tab: "voucher" }), {
    showPlans: true,
    defaultTab: "voucher",
  });
  assert.deepEqual(portalTabs({}), {
    showPlans: true,
    defaultTab: "voucher",
  });
  assert.deepEqual(portalTabs({ default_tab: "plans" }), {
    showPlans: true,
    defaultTab: "plans",
  });
});
