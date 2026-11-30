import assert from "node:assert/strict";
import test from "node:test";
import {
  fleetFilters,
  isFleetFilter,
  isProtectedOrg,
  parsePageParams,
  purgeDaysLeft,
  queryString,
  replaceSearch,
  toISOFromLocal,
} from "./platform-api.ts";
import { createOrgSchema, grantAdminSchema, lockReasonSchema } from "./platform-forms.ts";

test("queryString omits empty values and encodes the rest", () => {
  assert.equal(queryString({}), "");
  assert.equal(queryString({ a: "", b: undefined, c: null }), "");
  assert.equal(queryString({ status: "online", offset: 0, limit: 50 }), "?status=online&offset=0&limit=50");
  assert.equal(queryString({ action: "platform.org" }), "?action=platform.org");
});

test("parsePageParams clamps limit and offset", () => {
  assert.deepEqual(parsePageParams(new URLSearchParams()), { limit: 50, offset: 0 });
  assert.deepEqual(parsePageParams(new URLSearchParams("limit=10&offset=20")), { limit: 10, offset: 20 });
  assert.deepEqual(parsePageParams(new URLSearchParams("limit=999&offset=-4")), { limit: 200, offset: 0 });
  assert.deepEqual(parsePageParams(new URLSearchParams("limit=abc&offset=nope")), { limit: 50, offset: 0 });
  assert.deepEqual(parsePageParams(new URLSearchParams("limit=5.9&offset=2.1")), { limit: 5, offset: 2 });
});

test("replaceSearch updates and clears keys without dropping others", () => {
  const current = new URLSearchParams("status=online&offset=50");
  assert.equal(replaceSearch(current, { offset: 0, q: "gw" }), "status=online&offset=0&q=gw");
  assert.equal(replaceSearch(current, { status: "", offset: undefined }), "");
});

test("fleet filter guard only accepts known values", () => {
  assert.equal(isFleetFilter(""), true);
  assert.equal(isFleetFilter("offline_1h"), true);
  assert.equal(isFleetFilter("explode"), false);
  assert.equal(fleetFilters.length, 5);
});

test("purgeDaysLeft reports remaining restore days", () => {
  assert.equal(purgeDaysLeft(null), null);
  assert.equal(purgeDaysLeft("not-a-date"), null);
  const inThree = new Date(Date.now() + 3 * 24 * 60 * 60 * 1000 - 1000).toISOString();
  assert.equal(purgeDaysLeft(inThree), 3);
  const past = new Date(Date.now() - 1000).toISOString();
  assert.equal(purgeDaysLeft(past), 0);
});

test("toISOFromLocal rejects empty and invalid input", () => {
  assert.equal(toISOFromLocal(""), undefined);
  assert.equal(toISOFromLocal("not-a-date"), undefined);
  const iso = toISOFromLocal("2026-11-13T10:00");
  assert.ok(iso && iso.startsWith("2026-11-13T"));
});

test("createOrgSchema validates name, email and plan", () => {
  const ok = createOrgSchema.safeParse({
    name: "  Acme  ",
    owner_email: "Owner@Acme.test",
    owner_name: "",
    plan_id: "11111111-1111-4111-8111-111111111111",
  });
  assert.equal(ok.success, true);
  if (ok.success) {
    assert.equal(ok.data.name, "Acme");
    assert.equal(ok.data.owner_email, "owner@acme.test");
  }
  assert.equal(createOrgSchema.safeParse({ name: "A", owner_email: "x", plan_id: "nope" }).success, false);
});

test("grantAdminSchema and lock reasons", () => {
  assert.equal(grantAdminSchema.safeParse({ email: "a@b.co", role: "support" }).success, true);
  assert.equal(grantAdminSchema.safeParse({ email: "nope", role: "billing" }).success, false);
  assert.equal(lockReasonSchema.safeParse("ab").success, false);
  assert.equal(lockReasonSchema.safeParse("suspected compromise").success, true);
});

test("the live org helper is unchanged", () => {
  assert.equal(isProtectedOrg("506a3ec4-2337-492c-9897-8a0d213bace8"), true);
});

test("registration helpers", async () => {
  const { isRegistrationStatus, registrationStatusLabel, reviewBadge } = await import("./platform-api.ts");
  assert.equal(isRegistrationStatus("pending_review"), true);
  assert.equal(isRegistrationStatus(""), true);
  assert.equal(isRegistrationStatus("bogus"), false);
  assert.equal(registrationStatusLabel("pending_verification"), "Awaiting email confirmation");
  assert.equal(reviewBadge(0), null);
  assert.equal(reviewBadge(undefined), null);
  assert.equal(reviewBadge(7), "7");
  assert.equal(reviewBadge(150), "99+");
});
