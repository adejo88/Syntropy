import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { query } from "./query.ts";
import { ApiError, authFailed, roleForbidden } from "./errors.ts";

test("query drops empty values and encodes", () => {
  assert.equal(query({}), "");
  assert.equal(query({ q: "", status: undefined, org_id: null }), "");
  assert.equal(query({ q: "a b&c", limit: 50 }), "?q=a+b%26c&limit=50");
});

test("a role refusal is not a lost session", () => {
  const role = new ApiError(403, "PLATFORM_ROLE_FORBIDDEN", "no");
  assert.equal(roleForbidden(role), true);
  assert.equal(authFailed(role), false);
  assert.equal(authFailed(new ApiError(403, "AUTH_FORBIDDEN", "no")), true);
  assert.equal(authFailed(new ApiError(401, "", "no")), true);
  assert.equal(authFailed(new ApiError(409, "", "no")), false);
});

test("console client never asks for router credentials", () => {
  const text = readFileSync(new URL("./console.ts", import.meta.url), "utf8");
  for (const word of ["password", "secret", "wg_public_key", "telemetry_token"]) {
    assert.equal(text.includes(word), false, word);
  }
});
