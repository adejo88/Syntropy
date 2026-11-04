import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { isProtectedOrg, isSupportRead, purgeDaysLeft } from "./guard.ts";
import { limitState } from "./limits.ts";

test("support reads are the three organization GETs", () => {
  assert.equal(isSupportRead("GET", "/v1/orgs/me"), true);
  assert.equal(isSupportRead("GET", "/v1/sites"), true);
  assert.equal(isSupportRead("GET", "/v1/routers"), true);
  for (const path of [
    "/v1/platform/orgs/00000000-0000-0000-0000-000000000000/suspend",
    "/v1/platform/orgs/00000000-0000-0000-0000-000000000000/export",
    "/v1/activation/codes",
    "/v1/orgs/me/members",
  ]) {
    assert.equal(isSupportRead("GET", path), false, path);
    assert.equal(isSupportRead("POST", path), false, path);
  }
});

test("the live organization is protected in the console", () => {
  assert.equal(isProtectedOrg("506a3ec4-2337-492c-9897-8a0d213bace8"), true);
  assert.equal(isProtectedOrg("506A3EC4-2337-492C-9897-8A0D213BACE8"), true);
  assert.equal(isProtectedOrg("00000000-0000-0000-0000-000000000000"), false);
});

test("platform client does not store a token or replace the session", () => {
  const text = readFileSync(new URL("./platform.ts", import.meta.url), "utf8");
  assert.equal(text.includes("setSession"), false);
  assert.equal(text.includes("localStorage"), false);
  assert.equal(text.includes("sessionStorage"), false);
  assert.equal(text.includes("DecryptPaystackSecret"), false);
});

test("purgeDaysLeft counts down the 30-day window", () => {
  const now = Date.parse("2026-11-04T00:00:00Z");
  assert.equal(purgeDaysLeft({ purge_after: "2026-11-14T00:00:00Z" }, now), 10);
  assert.equal(purgeDaysLeft({ purge_after: "2026-11-01T00:00:00Z" }, now), 0);
  assert.equal(purgeDaysLeft({ purge_after: null }, now), null);
  assert.equal(purgeDaysLeft({ purge_after: "2026-11-14T00:00:00Z", purged_at: "2026-11-02T00:00:00Z" }, now), null);
});

test("setOrgStatus never fills in the delete confirmation", () => {
  const src = readFileSync(new URL("./platform.ts", import.meta.url), "utf8");
  assert.doesNotMatch(src, /body\.confirm = "delete"/);
});

test("limitState flags at and over limit (FR-40)", () => {
  assert.equal(limitState(2, 2), "at");
  assert.equal(limitState(3, 2), "over");
  assert.equal(limitState(1, 2), "ok");
  assert.equal(limitState(5, null), "none");
});
