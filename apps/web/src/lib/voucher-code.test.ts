import test from "node:test";
import assert from "node:assert/strict";
import {
  applyVoucherAliases,
  containsAmbiguousChars,
  groupVoucherCode,
  normalizeVoucherCode,
  sanitizeVoucherCode,
} from "./voucher-code.ts";

test("sanitize strips spaces and dashes, uppercases", () => {
  assert.equal(sanitizeVoucherCode(" ab12-cd34 "), "AB12CD34");
  assert.equal(sanitizeVoucherCode("0r9n 7e"), "0R9N7E");
});

test("aliases map only O I L U, never S or B", () => {
  const { code, aliasFixes } = applyVoucherAliases("0ILUSB");
  assert.equal(code, "011VSB");
  assert.equal(aliasFixes, 3);
});

test("alias pass is collision-free for crockford codes", () => {
  assert.equal(applyVoucherAliases("L0I1").code, "1011");
  assert.equal(applyVoucherAliases("U").code, "V");
});

test("containsAmbiguousChars detects mistyped crockford codes", () => {
  assert.equal(containsAmbiguousChars("A0V1"), false);
  assert.equal(containsAmbiguousChars("A0O1"), true);
});

test("groupVoucherCode shows the card shape for entry", () => {
  assert.equal(groupVoucherCode("b7k49mp2x5"), "B7K49-MP2X5");
  assert.equal(groupVoucherCode("SS1939546808"), "SS19-3954-6808");
  assert.equal(groupVoucherCode("AB12CD34"), "AB12-CD34");
  assert.equal(groupVoucherCode(""), "");
});

test("normalizeVoucherCode strips separators and punctuation for entry", () => {
  assert.equal(normalizeVoucherCode("b7k49-mp2x5"), "B7K49MP2X5");
  assert.equal(normalizeVoucherCode(" ab.12/cd "), "AB12CD");
});
