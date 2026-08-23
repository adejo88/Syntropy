import assert from "node:assert/strict";
import { test } from "node:test";
import { restoreStorageKey, sessionErrorMessage } from "./session-restore.ts";

test("restoreStorageKey is slug-scoped", () => {
  assert.equal(restoreStorageKey("lab"), "syntropy_restore_lab");
});

test("sessionErrorMessage maps SESSION_EXPIRED", () => {
  assert.match(sessionErrorMessage("SESSION_EXPIRED"), /session ended/i);
  assert.match(sessionErrorMessage("PROOF_INVALID"), /Could not restore/i);
  assert.equal(sessionErrorMessage("NOPE", "fallback"), "fallback");
});
