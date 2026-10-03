import assert from "node:assert/strict";
import { test } from "node:test";
import { takeHandoffParam } from "./handoff.ts";

test("takeHandoffParam keeps the bank-return secret and drops it from the query", () => {
  const out = takeHandoffParam(
    "?mac=aa%3Abb&link-login=http%3A%2F%2Flogin.hotspot%2Flogin&handoff=abc%2Bdef",
  );
  assert.equal(out.token, "abc+def");
  assert.equal(out.search.includes("handoff"), false);
  assert.equal(out.search.includes("mac=aa"), true);
  assert.equal(out.search.includes("link-login="), true);
});

test("takeHandoffParam is empty when the bank return has no secret", () => {
  const out = takeHandoffParam("?mac=aa");
  assert.equal(out.token, "");
  assert.equal(out.search, "?mac=aa");
});
