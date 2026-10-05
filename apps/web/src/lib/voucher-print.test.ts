import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildPremiumVoucherPrintHTML,
  groupVoucherCode,
  voucherFootnote,
} from "./voucher-print.ts";

test("groupVoucherCode groups 10 chars as 5-5", () => {
  assert.equal(groupVoucherCode("AB12CD34EF"), "AB12C-D34EF");
});

test("groupVoucherCode groups a prefixed 12-char code in fours", () => {
  assert.equal(groupVoucherCode("SS1939546808"), "SS19-3954-6808");
});

test("groupVoucherCode leaves short and odd-length codes ungrouped", () => {
  assert.equal(groupVoucherCode("AB12"), "AB12");
  assert.equal(groupVoucherCode("ABC1234"), "ABC1234");
});

test("groupVoucherCode ignores dashes already in the input", () => {
  assert.equal(groupVoucherCode("ss19-3954-6808"), "SS19-3954-6808");
});

test("voucherFootnote states only what the caller knows", () => {
  assert.equal(voucherFootnote({ shared_users: 1, max_redemptions: 1 }), "One device · Single use");
  assert.equal(
    voucherFootnote({ shared_users: 4, max_redemptions: 25 }),
    "4 devices · 25 redemptions",
  );
  assert.equal(voucherFootnote({ shared_users: 3 }), "3 devices");
  assert.equal(voucherFootnote({ max_redemptions: 1 }), "Single use");
  assert.equal(voucherFootnote({}), "Redeem at the login page");
});

test("printed card uses the grouped code and its own footnote", () => {
  const html = buildPremiumVoucherPrintHTML([
    {
      code: "SS1939546808",
      price_kobo: 20000,
      shared_users: 2,
      max_redemptions: 5,
    },
  ]);
  assert.ok(html.includes("SS19-3954-6808"));
  assert.ok(html.includes("2 devices · 5 redemptions"));
  assert.ok(!html.includes("One device · single use"));
});
