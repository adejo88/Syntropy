import assert from "node:assert/strict";
import test from "node:test";
import {
  ApiError,
  authFailed,
  clearSupportSession,
  currentSupport,
  exportOrg,
  formatKobo,
  formatWhen,
  isProtectedOrg,
  isSupportRead,
  message,
  protectedOrgID,
  setOrgStatus,
  setSupportSession,
  supportTokenFor,
} from "./platform-api.ts";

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

test("the live organization is protected against mutation and export", async () => {
  assert.equal(isProtectedOrg("506a3ec4-2337-492c-9897-8a0d213bace8"), true);
  assert.equal(isProtectedOrg("506A3EC4-2337-492C-9897-8A0D213BACE8"), true);
  assert.equal(isProtectedOrg("00000000-0000-0000-0000-000000000000"), false);

  await assert.rejects(
    exportOrg(protectedOrgID, "dummy-token"),
    (err: unknown) => {
      assert.equal(err instanceof ApiError, true);
      assert.equal((err as ApiError).status, 409);
      assert.equal((err as ApiError).code, "LIVE_ORG_PROTECTED");
      return true;
    },
  );

  await assert.rejects(
    setOrgStatus(protectedOrgID, "suspend", "Live Org", "dummy-token"),
    (err: unknown) => {
      assert.equal(err instanceof ApiError, true);
      assert.equal((err as ApiError).status, 409);
      assert.equal((err as ApiError).code, "LIVE_ORG_PROTECTED");
      return true;
    },
  );

  await assert.rejects(
    setOrgStatus(protectedOrgID, "delete", "Live Org", "dummy-token", "delete"),
    (err: unknown) => {
      assert.equal(err instanceof ApiError, true);
      assert.equal((err as ApiError).status, 409);
      assert.equal((err as ApiError).code, "LIVE_ORG_PROTECTED");
      return true;
    },
  );
});

test("authFailed recognises 401 and 403 only", () => {
  assert.equal(authFailed(new ApiError(401, "UNAUTHORIZED", "nope")), true);
  assert.equal(authFailed(new ApiError(403, "AUTH_FORBIDDEN", "nope")), true);
  assert.equal(authFailed(new ApiError(403, "PLATFORM_ROLE_FORBIDDEN", "nope")), false);
  assert.equal(authFailed(new ApiError(409, "LIVE_ORG_PROTECTED", "nope")), false);
  assert.equal(authFailed(new ApiError(500, "INTERNAL", "nope")), false);
  assert.equal(authFailed(new ApiError(503, "PLATFORM_CHECK_FAILED", "nope")), false);
  assert.equal(authFailed(new Error("generic error")), false);
});

test("support session tracking keeps orgID and token isolated", () => {
  clearSupportSession();
  assert.equal(currentSupport(), null);
  setSupportSession("org-123", "sup-token-xyz");
  assert.equal(supportTokenFor("org-123"), "sup-token-xyz");
  assert.equal(supportTokenFor("org-999"), null);
  assert.deepEqual(currentSupport(), { orgID: "org-123", token: "sup-token-xyz" });
  clearSupportSession();
  assert.equal(currentSupport(), null);
  assert.equal(supportTokenFor("org-123"), null);
});

test("formatting helpers handle edge cases and nulls", () => {
  assert.equal(formatWhen(null), "—");
  assert.equal(formatWhen("invalid-date"), "—");
  assert.equal(formatKobo(null), "—");
  assert.equal(formatKobo(500000), "500,000 kobo");
  assert.equal(message(new Error("custom error"), "fallback"), "custom error");
  assert.equal(message("not an error", "fallback"), "fallback");
});
