import assert from "node:assert/strict";
import { test } from "node:test";
import { accessTokenAfterSwitch } from "./org-switch.ts";

const eddsa = "header.payload.sig";

test("stores a returned access token", () => {
  assert.equal(accessTokenAfterSwitch(eddsa, "header.new.sig"), "header.new.sig");
});

test("keeps the working EdDSA token when the response omits one", () => {
  assert.equal(accessTokenAfterSwitch(eddsa, undefined), eddsa);
  assert.equal(accessTokenAfterSwitch(eddsa, null), eddsa);
  assert.equal(accessTokenAfterSwitch(eddsa, ""), eddsa);
  assert.equal(accessTokenAfterSwitch(eddsa, "   "), eddsa);
});
