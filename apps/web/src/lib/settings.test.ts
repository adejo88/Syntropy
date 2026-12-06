import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  settingsHref,
  SETTINGS_TAB_IDS,
  paymentEnvironment,
  durationInput,
  durationSeconds,
} from "./settings.ts";
import {
  brandingSchema,
  inviteMemberSchema,
  gracePolicySchema,
} from "./validation/settings.ts";

describe("settings navigation", () => {
  it("preserves unrelated query state while replacing the section", () => {
    assert.equal(
      settingsHref(
        "/admin/settings",
        "tab=general&site=a&filter=two+words",
        "portal",
      ),
      "/admin/settings?tab=portal&site=a&filter=two+words",
    );
  });

  it("keeps the flat rail order used by Settings", () => {
    assert.deepEqual([...SETTINGS_TAB_IDS], [
      "general",
      "billing",
      "team",
      "account",
      "payments",
      "grace",
      "portal",
      "notifications",
    ]);
  });
});
describe("provider environment", () => {
  it("uses known key prefixes for Paystack and Monnify", () => {
    assert.equal(
      paymentEnvironment("paystack", "pk_live_example", "test"),
      "live",
    );
    assert.equal(
      paymentEnvironment("paystack", "pk_test_example", "live"),
      "test",
    );
    assert.equal(
      paymentEnvironment("monnify", "MK_PROD_example", "test"),
      "live",
    );
    assert.equal(
      paymentEnvironment("monnify", "MK_TEST_example", "live"),
      "test",
    );
  });
  it("honors OPay selection even when a key contains the word live", () => {
    assert.equal(
      paymentEnvironment("opay", "OPAYPUBLiveExample", "test"),
      "test",
    );
    assert.equal(paymentEnvironment("opay", "OPAYPUBExample", "live"), "live");
  });
});
describe("grace duration editing", () => {
  it("round trips exact seconds including non-whole-minute stored policies", () => {
    for (const seconds of [0, 1, 61, 179, 180, 300, 3600, 86400, 172800]) {
      const input = durationInput(seconds);
      assert.equal(durationSeconds(input.value, input.unit), seconds);
    }
    assert.deepEqual(durationInput(61), { value: 61, unit: "seconds" });
  });
  it("rejects fractional seconds, empty numeric values and out-of-range windows", () => {
    const baseline = {
      enabled: false,
      max_duration_sec: 300,
      payment_intent_ttl_sec: 3600,
      late_fulfill_days: 7,
    };
    assert.equal(
      gracePolicySchema.safeParse({ ...baseline, max_duration_sec: 60.5 })
        .success,
      false,
    );
    assert.equal(
      gracePolicySchema.safeParse({ ...baseline, max_duration_sec: NaN })
        .success,
      false,
    );
    assert.equal(
      gracePolicySchema.safeParse({ ...baseline, payment_intent_ttl_sec: 59 })
        .success,
      false,
    );
    assert.equal(
      gracePolicySchema.safeParse({ ...baseline, late_fulfill_days: 31 })
        .success,
      false,
    );
  });
});
describe("settings form contracts", () => {
  it("invites by email and role only, and never accepts an owner role or a password field", () => {
    const member = {
      email: "COLLEAGUE@example.test",
      role: "viewer",
    };
    assert.equal(
      inviteMemberSchema.parse(member).email,
      "colleague@example.test",
    );
    assert.equal(
      inviteMemberSchema.safeParse({ ...member, role: "owner" }).success,
      false,
    );
    // Extra password fields are stripped by the schema; the API rejects them.
    const withPassword = inviteMemberSchema.parse({
      ...member,
      password: "should-be-ignored",
    } as typeof member & { password: string });
    assert.equal("password" in withPassword, false);
  });
  it("accepts nullable saved branding and uploaded paths while rejecting invalid colors and checkout modes", () => {
    assert.equal(
      brandingSchema.safeParse({
        primary_color: null,
        custom_terms_text: null,
        logo_url:
          "/v1/public/sites/550e8400-e29b-41d4-a716-446655440000/media/logo",
      }).success,
      true,
    );
    assert.equal(
      brandingSchema.safeParse({ primary_color: "not-a-color" }).success,
      false,
    );
    assert.equal(
      brandingSchema.safeParse({ default_tab: "unknown" }).success,
      false,
    );
  });
});
