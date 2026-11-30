import assert from "node:assert/strict";
import test from "node:test";
import {
  clearSession,
  clearSupportSession,
  currentSupport,
  getAccessToken,
  setSession,
  setSupportSession,
  supportTokenFor,
} from "./session.ts";

test("access token stays in memory", () => {
  const writes: string[] = [];
  const storage = {
    setItem(key: string) {
      writes.push(key);
    },
    getItem() {
      return null;
    },
    removeItem() {},
  };
  Object.defineProperty(globalThis, "localStorage", { configurable: true, value: storage });
  Object.defineProperty(globalThis, "sessionStorage", { configurable: true, value: storage });
  setSession("access-token");
  assert.equal(getAccessToken(), "access-token");
  clearSession();
  assert.equal(getAccessToken(), null);
  assert.deepEqual(writes, []);
});

test("support token does not replace the platform token", () => {
  setSession("platform-token");
  setSupportSession("org-1", "support-token");
  assert.equal(getAccessToken(), "platform-token");
  assert.equal(supportTokenFor("org-1"), "support-token");
  assert.equal(supportTokenFor("org-2"), null);
  assert.deepEqual(currentSupport(), { orgID: "org-1", token: "support-token" });
  clearSupportSession();
  assert.equal(getAccessToken(), "platform-token");
  assert.equal(currentSupport(), null);
  clearSession();
});
