import test from "node:test";
import assert from "node:assert/strict";
import {
  applyVoucherAliases,
  containsAmbiguousChars,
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
