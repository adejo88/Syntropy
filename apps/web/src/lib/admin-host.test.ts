import assert from "node:assert/strict";
import { test } from "node:test";
import { adminCsp, decideHost, hostnameOf, isAdminHost, parseAdminHosts } from "./admin-host.ts";

test("hostnameOf strips port, case and trailing dot", () => {
  assert.equal(hostnameOf("Admin.Syntropy.com.ng:443"), "admin.syntropy.com.ng");
  assert.equal(hostnameOf("admin.localhost:3000"), "admin.localhost");
  assert.equal(hostnameOf("syntropy.com.ng."), "syntropy.com.ng");
  assert.equal(hostnameOf("[::1]:3000"), "[::1]");
  assert.equal(hostnameOf(null), "");
});

test("admin host defaults to the admin.* label and honours configuration", () => {
  assert.equal(isAdminHost("admin.syntropy.com.ng", []), true);
  assert.equal(isAdminHost("admin.localhost:3000", []), true);
  assert.equal(isAdminHost("syntropy.com.ng", []), false);
  assert.equal(isAdminHost("admin", []), false);
  assert.equal(isAdminHost("notadmin.syntropy.com.ng", []), false);
  const configured = parseAdminHosts("https://ops.example.test, console.example.test:8443");
  assert.deepEqual(configured, ["ops.example.test", "console.example.test"]);
  assert.equal(isAdminHost("ops.example.test", configured), true);
  assert.equal(isAdminHost("admin.syntropy.com.ng", configured), false);
});

test("admin host serves only /platform and shared paths", () => {
  const d = (p: string) => decideHost("admin.syntropy.com.ng", p, []);
  assert.deepEqual(d("/"), { action: "redirect", site: "admin", location: "/platform" });
  for (const p of ["/platform", "/platform/organizations/x", "/platform/setup", "/v1/auth/login", "/_next/static/c.js", "/healthz"]) {
    assert.equal(d(p).action, "next", p);
  }
  for (const p of ["/admin", "/admin/sites", "/login", "/p/abc", "/agent", "/get-started", "/platformx", "/docs", "/setup-admin"]) {
    assert.equal(d(p).action, "not-found", p);
  }
});

test("tenant host refuses platform routes and the retired setup page", () => {
  const d = (p: string) => decideHost("syntropy.com.ng", p, []);
  for (const p of ["/platform", "/platform/plans", "/setup-admin"]) {
    assert.equal(d(p).action, "not-found", p);
  }
  for (const p of ["/", "/admin", "/login", "/p/abc", "/v1/sites", "/platformx"]) {
    assert.equal(d(p).action, "next", p);
  }
});

test("admin CSP is nonce-strict and has no unsafe-eval in production", () => {
  const csp = adminCsp("abc123", false);
  assert.match(csp, /script-src 'self' 'nonce-abc123' 'strict-dynamic'(;|$)/);
  assert.doesNotMatch(csp, /unsafe-eval/);
  assert.match(csp, /frame-ancestors 'none'/);
  assert.match(csp, /connect-src 'self'(;|$)/);
  assert.match(adminCsp("n", true), /'unsafe-eval'/);
});
