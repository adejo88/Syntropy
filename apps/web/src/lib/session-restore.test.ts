import assert from "node:assert/strict";
import { test } from "node:test";
import { restoreStorageKey, sessionErrorMessage } from "./session-restore.ts";

test("restoreStorageKey is slug-scoped", () => {
  assert.equal(restoreStorageKey("lab"), "syntropy_restore_lab");
});

test("sessionErrorMessage returns guest-facing copy", () => {
  assert.match(sessionErrorMessage("SESSION_EXPIRED"), /session ended/i);
  assert.match(sessionErrorMessage("VOUCHER_USED"), /already been used/i);
  assert.match(sessionErrorMessage("VOUCHER_REDEEM_BY"), /expired before first use/i);
  assert.match(sessionErrorMessage("VOUCHER_NOT_FOUND"), /can't find that code/i);
  assert.match(sessionErrorMessage("PROOF_INVALID"), /restore code/i);
  assert.match(sessionErrorMessage("RESTORE_INVALID"), /restore code/i);
  assert.equal(sessionErrorMessage("NOPE", "fallback"), "fallback");
});

test("sessionErrorMessage explains device, site and takeover refusals", () => {
  assert.match(sessionErrorMessage("VOUCHER_DEVICE_LOCKED"), /another phone/i);
  assert.match(sessionErrorMessage("VOUCHER_DEVICE_LOCKED"), /restore code|session code/i);
  assert.match(sessionErrorMessage("VOUCHER_WRONG_SITE"), /another location/i);
  assert.match(sessionErrorMessage("VOUCHER_TAKEOVER_LIMIT"), /wait a minute/i);
  assert.match(sessionErrorMessage("VOUCHER_ALL_DEVICES_ONLINE"), /disconnect one/i);
  for (const code of [
    "VOUCHER_DEVICE_LOCKED",
    "VOUCHER_WRONG_SITE",
    "VOUCHER_TAKEOVER_LIMIT",
    "VOUCHER_ALL_DEVICES_ONLINE",
  ]) {
    // Server text must not leak through for known codes.
    assert.notEqual(sessionErrorMessage(code, "server text"), "server text");
  }
});
