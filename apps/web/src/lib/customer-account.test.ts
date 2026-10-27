import assert from "node:assert/strict";
import { test } from "node:test";
import { accountWrite, portalFetch } from "./customer-account.ts";

test("account-aware checkout stays same-origin and attaches session CSRF", async () => {
  const original = globalThis.fetch;
  const calls: { path: string; init?: RequestInit }[] = [];
  globalThis.fetch = async (input, init) => {
    calls.push({ path: String(input), init });
    return Response.json(
      calls.length === 1
        ? { authenticated: true, csrf_token: "csrf-test" }
        : { ok: true },
    );
  };
  try {
    await portalFetch("https://separate-api.example/v1/portal/intents", {
      method: "POST",
      body: "{}",
    });
    assert.equal(calls[0].path, "/v1/portal/account-session");
    assert.equal(calls[1].path, "/v1/portal/intents");
    assert.equal(calls[1].init?.credentials, "same-origin");
    assert.equal(
      new Headers(calls[1].init?.headers).get("X-Customer-CSRF"),
      "csrf-test",
    );
  } finally {
    globalThis.fetch = original;
  }
});

test("a rejected session cannot silently submit a guest purchase", async () => {
  const original = globalThis.fetch;
  let calls = 0;
  globalThis.fetch = async () => {
    calls++;
    return Response.json(
      { error: { message: "Sign in again" } },
      { status: 401 },
    );
  };
  try {
    await assert.rejects(
      portalFetch("/v1/portal/intents", { method: "POST", body: "{}" }),
      /Sign in again/,
    );
    assert.equal(calls, 1);
  } finally {
    globalThis.fetch = original;
  }
});

test("registration uses pre-auth CSRF and requires no email or SMS field", async () => {
  const original = globalThis.fetch;
  const calls: { path: string; init?: RequestInit }[] = [];
  globalThis.fetch = async (input, init) => {
    calls.push({ path: String(input), init });
    return Response.json(
      calls.length === 1
        ? { authenticated: false, csrf_token: "preauth-test" }
        : { authenticated: true },
    );
  };
  try {
    await accountWrite("test-hotspot", "/register", {
      phone: "08012345678",
      password: "a long customer passphrase",
    });
    assert.equal(calls[0].path, "/v1/portal/test-hotspot/account/auth-context");
    assert.equal(
      new Headers(calls[1].init?.headers).get("X-Customer-CSRF"),
      "preauth-test",
    );
    assert.deepEqual(Object.keys(JSON.parse(String(calls[1].init?.body))), [
      "phone",
      "password",
    ]);
  } finally {
    globalThis.fetch = original;
  }
});
