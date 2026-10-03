import assert from "node:assert/strict";
import { test } from "node:test";
import { restoreStorageKey, sessionErrorMessage } from "./session-restore.ts";

test("restoreStorageKey is slug-scoped", () => {
  assert.equal(restoreStorageKey("lab"), "syntropy_restore_lab");
});

test("sessionErrorMessage returns guest-facing copy", () => {
  assert.match(sessionErrorMessage("SESSION_EXPIRED"), /session ended/i);
  assert.match(sessionErrorMessage("VOUCHER_USED"), /already been used/i);
  assert.match(sessionErrorMessage("VOUCHER_NOT_FOUND"), /can't find that code/i);
  assert.match(sessionErrorMessage("PROOF_INVALID"), /restore code/i);
  assert.match(sessionErrorMessage("RESTORE_INVALID"), /restore code/i);
  assert.equal(sessionErrorMessage("NOPE", "fallback"), "fallback");
});
