import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import {
  decodeClaims,
  getPlatformToken,
  platformFetch,
  platformLogin,
  refreshPlatform,
  resetPlatformSessionForTest,
} from "./platform-session.ts";

function jwt(claims: Record<string, unknown>): string {
  const b = (o: unknown) => Buffer.from(JSON.stringify(o)).toString("base64url");
  return `${b({ alg: "HS256" })}.${b(claims)}.sig`;
}

type Call = { url: string; init: RequestInit };
let calls: Call[] = [];
function mockFetch(handler: (url: string, init: RequestInit) => Response) {
  calls = [];
  globalThis.fetch = (async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    return handler(url, init);
  }) as typeof fetch;
}
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => resetPlatformSessionForTest());

test("decodeClaims reads base64url payloads", () => {
  assert.equal(decodeClaims(jwt({ plat: true, email: "a@b.c" }))?.plat, true);
  assert.equal(decodeClaims("nope"), null);
});

test("login keeps the token in memory only and sends the platform header", async () => {
  const tok = jwt({ iss: "syntropy-authula" });
  mockFetch(() => json(200, { access_token: tok, member: { is_platform_admin: true } }));
  const r = await platformLogin(" Owner@Example.test ", "pw");
  assert.deepEqual(r, { ok: true });
  assert.equal(getPlatformToken(), tok);
  const h = new Headers(calls[0].init.headers);
  assert.equal(h.get("X-Syntropy-Client"), "admin");
  assert.equal(calls[0].url, "/v1/auth/login");
  assert.equal(JSON.parse(String(calls[0].init.body)).email, "owner@example.test");
  assert.equal(typeof (globalThis as { localStorage?: unknown }).localStorage, "undefined");
});

test("login surfaces the TOTP challenge", async () => {
  mockFetch(() => json(401, { error: { code: "MFA_REQUIRED", message: "x" } }));
  assert.deepEqual(await platformLogin("a@b.c", "pw"), { ok: false, mfa: "required" });
  mockFetch(() => json(401, { error: { code: "MFA_INVALID", message: "x" } }));
  assert.deepEqual(await platformLogin("a@b.c", "pw", "123 456"), { ok: false, mfa: "invalid" });
  assert.equal(JSON.parse(String(calls[0].init.body)).totp_code, "123456");
});

test("login accepts the member platform flag when the token has no plat claim", async () => {
  const tok = jwt({ iss: "syntropy-authula" });
  mockFetch(() => json(200, { access_token: tok, member: { is_platform_admin: true } }));
  const r = await platformLogin("admin@syntropy.local", "pw");
  assert.deepEqual(r, { ok: true });
  assert.equal(getPlatformToken(), tok);
});

test("a member that is not a platform admin is refused even when the token says plat", async () => {
  mockFetch((url) =>
    url.endsWith("/login")
      ? json(200, { access_token: jwt({ plat: true }), member: { is_platform_admin: false } })
      : new Response(null, { status: 204 }),
  );
  const r = await platformLogin("a@b.c", "pw");
  assert.equal(r.ok, false);
  assert.equal(getPlatformToken(), null);
});

test("refresh accepts the member platform flag", async () => {
  const fresh = jwt({ iss: "syntropy-authula" });
  mockFetch(() => json(200, { access_token: fresh, member: { is_platform_admin: true } }));
  assert.equal(await refreshPlatform(), fresh);
  assert.equal(getPlatformToken(), fresh);
});

test("a token without plat is refused and logged out", async () => {
  mockFetch((url) => (url.endsWith("/login") ? json(200, { access_token: jwt({ plat: false }) }) : new Response(null, { status: 204 })));
  const r = await platformLogin("a@b.c", "pw");
  assert.equal(r.ok, false);
  assert.equal(getPlatformToken(), null);
  assert.ok(calls.some((c) => c.url === "/v1/auth/logout"));
});

test("concurrent refreshes share one request and a 401 retries once", async () => {
  const fresh = jwt({ iss: "syntropy-authula", n: 2 });
  let refreshes = 0;
  mockFetch((url, init) => {
    if (url === "/v1/auth/refresh") {
      refreshes++;
      return json(200, { access_token: fresh, member: { is_platform_admin: true } });
    }
    const auth = new Headers(init.headers).get("Authorization");
    return auth === `Bearer ${fresh}` ? json(200, { ok: true }) : json(401, {});
  });
  await Promise.all([refreshPlatform(), refreshPlatform()]);
  assert.equal(refreshes, 1);
  const res = await platformFetch("/v1/platform/me");
  assert.equal(res.status, 200);
});
