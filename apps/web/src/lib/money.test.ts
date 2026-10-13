import assert from "node:assert/strict";
import test from "node:test";
import { nairaToKobo, financialRequestKey } from "./money.ts";
test("decimal currency parsing preserves every kobo", () => {
  assert.equal(nairaToKobo("0.29"), 29);
  assert.equal(nairaToKobo("123456789.09"), 12345678909);
  assert.equal(nairaToKobo("90000000000"), 9000000000000);
  for (const value of [
    "0",
    "-1",
    "1.001",
    "1e3",
    "Infinity",
    "1,000",
    "90000000000.01",
    "",
  ]) {
    assert.throws(() => nairaToKobo(value));
  }
});
test("financial retries retain identity until the submitted payload changes", () => {
  const first = financialRequestKey(null, '{"amount":29}');
  assert.deepEqual(financialRequestKey(first, '{"amount":29}'), first);
  assert.notEqual(financialRequestKey(first, '{"amount":30}').key, first.key);
});
