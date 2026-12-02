import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import { authFetch, refreshAdminAccess, resetAdminSessionForTest } from "./admin-session.ts";
import {
  getAdminToken,
  getRefreshToken,
  isTokenExpired,
  setAdminSession,
  setAdminToken,
  setRefreshToken,
  subscribeStorage,
  tokenExpiryMs,
} from "./auth-storage.ts";

function makeMemoryStorage() {
  const map = new Map<string, string>();
  return {
    getItem: (k: string) => map.get(k) ?? null,
    setItem: (k: string, v: string) => {
      map.set(k, String(v));
    },
    removeItem: (k: string) => {
      map.delete(k);
    },
    clear: () => map.clear(),
  };
}

function jwt(claims: Record<string, unknown>): string {
  const b = (o: unknown) => Buffer.from(JSON.stringify(o)).toString("base64url");
  return `${b({ alg: "HS256", typ: "JWT" })}.${b(claims)}.sig`;
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

let dispatchedEvents: string[] = [];

beforeEach(() => {
  resetAdminSessionForTest();
  dispatchedEvents = [];
  const ls = makeMemoryStorage();
  const ss = makeMemoryStorage();
  const listeners = new Map<string, Set<EventListener>>();
  Object.defineProperty(globalThis, "localStorage", { value: ls, configurable: true });
  Object.defineProperty(globalThis, "sessionStorage", { value: ss, configurable: true });
  Object.defineProperty(globalThis, "navigator", { value: {}, configurable: true });
  Object.defineProperty(globalThis, "window", {
    value: {
      addEventListener: (type: string, fn: EventListener) => {
        if (!listeners.has(type)) listeners.set(type, new Set());
        listeners.get(type)!.add(fn);
      },
      removeEventListener: (type: string, fn: EventListener) => {
        listeners.get(type)?.delete(fn);
      },
      dispatchEvent: (ev: Event) => {
        dispatchedEvents.push(ev.type);
        for (const fn of listeners.get(ev.type) ?? []) fn(ev);
        return true;
      },
    },
    configurable: true,
  });
});

test("refresh token persists in localStorage across tabs/reopens", () => {
  setRefreshToken("refresh-abc");
  Object.defineProperty(globalThis, "sessionStorage", {
    value: makeMemoryStorage(),
    configurable: true,
  });
  assert.equal(getRefreshToken(), "refresh-abc");
});

test("legacy sessionStorage refresh token migrates into localStorage on read", () => {
  sessionStorage.setItem("syntropy_admin_refresh", "legacy-ref");
  assert.equal(getRefreshToken(), "legacy-ref");
  assert.equal(localStorage.getItem("syntropy_admin_refresh"), "legacy-ref");
  assert.equal(sessionStorage.getItem("syntropy_admin_refresh"), null);
});

test("same-tab token updates notify subscribeStorage listeners", () => {
  let calls = 0;
  const unsub = subscribeStorage(() => {
    calls++;
  });
  setAdminToken("tok-1");
  assert.equal(getAdminToken(), "tok-1");
  assert.equal(calls, 1);
  unsub();
});

test("isTokenExpired decodes base64url JWT payloads containing - or _", () => {
  const exp = Math.floor(Date.now() / 1000) - 60;
  const expired = jwt({ sub: "user?>?>", exp });
  assert.match(expired.split(".")[1], /[-_]/);
  assert.equal(isTokenExpired(expired), true);
  assert.equal(tokenExpiryMs(expired), exp * 1000);
});

test("concurrent authFetch calls on expired token share one single-use refresh", async () => {
  const nowSec = Math.floor(Date.now() / 1000);
  const oldAccess = jwt({ sub: "u1", exp: nowSec - 10 });
  const freshAccess = jwt({ sub: "u1", exp: nowSec + 900 });
  let activeRefresh = "refresh-1";
  let refreshCount = 0;

  setAdminSession(oldAccess, activeRefresh);

  globalThis.fetch = (async (url: string, init: RequestInit = {}) => {
    if (String(url).endsWith("/v1/auth/refresh")) {
      refreshCount++;
      // Simulate microtask/network delay so concurrent callers overlap.
      await new Promise((r) => setTimeout(r, 10));
      const body = JSON.parse(String(init.body)) as { refresh_token?: string };
      if (body.refresh_token !== activeRefresh) {
        return json(401, { error: { code: "AUTH_UNAUTHORIZED" } });
      }
      activeRefresh = "refresh-2";
      return json(200, {
        access_token: freshAccess,
        refresh_token: activeRefresh,
      });
    }
    const auth = new Headers(init.headers).get("Authorization");
    return auth === `Bearer ${freshAccess}` ? json(200, { ok: true }) : json(401, {});
  }) as typeof fetch;

  const responses = await Promise.all([
    authFetch("/v1/orgs/me", oldAccess),
    authFetch("/v1/reports/pnl", oldAccess),
    authFetch("/v1/routers", oldAccess),
    authFetch("/v1/aaa/overview", oldAccess),
    authFetch("/v1/payments/recent", oldAccess),
  ]);

  assert.equal(refreshCount, 1);
  for (const res of responses) {
    assert.equal(res.status, 200);
  }
  assert.equal(getAdminToken(), freshAccess);
  assert.equal(getRefreshToken(), "refresh-2");
  assert.deepEqual(dispatchedEvents, []);
});

test("authFetch reuses an already-refreshed stored token instead of refreshing again", async () => {
  const nowSec = Math.floor(Date.now() / 1000);
  const staleAccess = jwt({ sub: "u1", exp: nowSec - 10 });
  const freshAccess = jwt({ sub: "u1", exp: nowSec + 900 });
  let refreshCount = 0;

  setAdminSession(freshAccess, "refresh-current");

  globalThis.fetch = (async (url: string, init: RequestInit = {}) => {
    if (String(url).endsWith("/v1/auth/refresh")) {
      refreshCount++;
      return json(500, {});
    }
    const auth = new Headers(init.headers).get("Authorization");
    return auth === `Bearer ${freshAccess}` ? json(200, { ok: true }) : json(401, {});
  }) as typeof fetch;

  const res = await authFetch("/v1/orgs/me", staleAccess);
  assert.equal(res.status, 200);
  assert.equal(refreshCount, 0);
});

test("concurrent 401 responses share one refresh and retry once", async () => {
  const nowSec = Math.floor(Date.now() / 1000);
  const revokedAccess = jwt({ sub: "u1", exp: nowSec + 300 });
  const freshAccess = jwt({ sub: "u1", exp: nowSec + 900 });
  let activeRefresh = "refresh-1";
  let refreshCount = 0;

  setAdminSession(revokedAccess, activeRefresh);

  globalThis.fetch = (async (url: string, init: RequestInit = {}) => {
    if (String(url).endsWith("/v1/auth/refresh")) {
      refreshCount++;
      await new Promise((r) => setTimeout(r, 10));
      const body = JSON.parse(String(init.body)) as { refresh_token?: string };
      if (body.refresh_token !== activeRefresh) {
        return json(401, {});
      }
      activeRefresh = "refresh-2";
      return json(200, { access_token: freshAccess, refresh_token: activeRefresh });
    }
    const auth = new Headers(init.headers).get("Authorization");
    return auth === `Bearer ${freshAccess}` ? json(200, { ok: true }) : json(401, {});
  }) as typeof fetch;

  const [r1, r2] = await Promise.all([
    authFetch("/v1/sites", revokedAccess),
    authFetch("/v1/routers", revokedAccess),
  ]);

  assert.equal(refreshCount, 1);
  assert.equal(r1.status, 200);
  assert.equal(r2.status, 200);
  assert.equal(getRefreshToken(), "refresh-2");
});

test("transient 503 or network error during refresh preserves refresh token", async () => {
  const nowSec = Math.floor(Date.now() / 1000);
  const expired = jwt({ sub: "u1", exp: nowSec - 10 });
  setAdminSession(expired, "refresh-keep");

  globalThis.fetch = (async () => json(503, { error: "unavailable" })) as typeof fetch;

  const outcome = await refreshAdminAccess(expired);
  assert.equal(outcome.token, "");
  assert.equal(outcome.rejected, false);
  assert.equal(getRefreshToken(), "refresh-keep");
  assert.deepEqual(dispatchedEvents, []);

  globalThis.fetch = (async () => {
    throw new Error("offline");
  }) as typeof fetch;

  await assert.rejects(() => authFetch("/v1/orgs/me", expired), /Unable to refresh/);
  assert.equal(getRefreshToken(), "refresh-keep");
  assert.deepEqual(dispatchedEvents, []);
});

test("explicit 401 from refresh clears tokens and dispatches syntropy_auth_expired", async () => {
  const nowSec = Math.floor(Date.now() / 1000);
  const expired = jwt({ sub: "u1", exp: nowSec - 10 });
  setAdminSession(expired, "refresh-bad");

  globalThis.fetch = (async () => json(401, { error: { code: "AUTH_UNAUTHORIZED" } })) as typeof fetch;

  await assert.rejects(() => authFetch("/v1/orgs/me", expired), /Session expired/);
  assert.equal(getAdminToken(), "");
  assert.equal(getRefreshToken(), "");
  assert.deepEqual(dispatchedEvents, ["syntropy_auth_expired"]);
});
