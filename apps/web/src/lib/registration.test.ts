import assert from "node:assert/strict";
import test from "node:test";
import {
  BUSINESS_TYPES,
  COMPANY_FIELDS,
  NIGERIA_STATES,
  companyStepSchema,
  contactStepSchema,
  fieldErrors,
  formatNigerianPhone,
  normalizeNigerianPhone,
  orderedErrors,
  readSubmitResponse,
  registrationSchema,
} from "./registration.ts";

test("normalizeNigerianPhone accepts local and international mobile formats", () => {
  for (const [input, want] of [
    ["08031234567", "+2348031234567"],
    ["0803 123 4567", "+2348031234567"],
    ["+234 803 123 4567", "+2348031234567"],
    ["2348031234567", "+2348031234567"],
    ["(0913) 123-4567", "+2349131234567"],
    ["07061234567", "+2347061234567"],
  ]) {
    assert.equal(normalizeNigerianPhone(input!), want, input);
  }
  for (const bad of ["", "0803123456", "+44 7911 123456", "08231234567", "8031234567", "+2340803123456"]) {
    assert.equal(normalizeNigerianPhone(bad), "", bad);
  }
  assert.equal(formatNigerianPhone("+2348031234567"), "+234 803 123 4567");
});

test("states list matches the API (36 states + FCT)", () => {
  assert.equal(NIGERIA_STATES.length, 37);
  assert.ok(NIGERIA_STATES.includes("FCT - Abuja"));
  assert.equal(BUSINESS_TYPES.length, 10);
});

const company = {
  company_name: "  Lekki   Hotspots ",
  business_type: "hotel",
  state: "Lagos",
  city: "Lekki",
  expected_sites: "2-5",
  expected_routers: "3-10",
};
const contact = {
  contact_name: "Ada Obi",
  email: " Ada@Lekki.NG ",
  phone: "0803 123 4567",
  heard_from: "",
  notes: "",
  consent: true,
};

test("valid application normalizes like the server", () => {
  const parsed = registrationSchema.safeParse({ ...company, ...contact });
  assert.ok(parsed.success, JSON.stringify(parsed.error?.issues));
  assert.equal(parsed.data.company_name, "Lekki Hotspots");
  assert.equal(parsed.data.email, "ada@lekki.ng");
  assert.equal(parsed.data.phone, "+2348031234567");
});

test("step schemas report one message per field in screen order", () => {
  const step1 = companyStepSchema.safeParse({ ...company, company_name: "x", state: "Atlantis", city: "" });
  assert.equal(step1.success, false);
  const errs = fieldErrors(step1.error!.issues);
  assert.deepEqual(
    orderedErrors(errs, COMPANY_FIELDS).map((e) => e.field),
    ["company_name", "state", "city"],
  );
  const step2 = contactStepSchema.safeParse({ ...contact, phone: "+44 7911 123456", consent: false });
  assert.equal(step2.success, false);
  const errs2 = fieldErrors(step2.error!.issues);
  assert.match(errs2.phone ?? "", /Nigerian mobile/);
  assert.match(errs2.consent ?? "", /privacy notice/);
});

test("web addresses are refused in names", () => {
  const r = companyStepSchema.safeParse({ ...company, company_name: "Cheap www.spam.test" });
  assert.equal(r.success, false);
});

test("readSubmitResponse maps API answers", () => {
  assert.deepEqual(readSubmitResponse(202, { next: "review" }), { kind: "accepted", next: "review" });
  assert.deepEqual(readSubmitResponse(202, { next: "verify_email" }), { kind: "accepted", next: "verify_email" });
  assert.deepEqual(
    readSubmitResponse(422, { error: { code: "REGISTRATION_INVALID", details: { fields: { phone: "bad" } } } }),
    { kind: "invalid", fields: { phone: "bad" } },
  );
  assert.equal(readSubmitResponse(400, { error: { code: "REGISTRATION_FORM_EXPIRED" } }).kind, "expired");
  assert.equal(readSubmitResponse(400, { error: { code: "REGISTRATION_CHALLENGE_FAILED" } }).kind, "challenge");
  assert.equal(readSubmitResponse(429, {}).kind, "throttled");
  assert.equal(readSubmitResponse(500, null).kind, "error");
});
