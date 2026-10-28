import assert from "node:assert/strict";
import test from "node:test";
import { clearSession, getAccessToken, setSession } from "./session.ts";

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
