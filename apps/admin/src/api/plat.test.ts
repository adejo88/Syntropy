import assert from "node:assert/strict";
import test from "node:test";
import { hasPlatClaim, tokenIdentity } from "./plat.ts";

function token(payload: object): string {
  const body = Buffer.from(JSON.stringify(payload)).toString("base64url");
  return `eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.${body}.sig`;
}

test("absent plat claim is refused", () => {
  assert.equal(hasPlatClaim(token({ typ: "member", role: "owner" })), false);
});

test("plat true is the system console", () => {
  assert.equal(hasPlatClaim(token({ plat: true, typ: "member" })), true);
});

test("plat false is refused", () => {
  assert.equal(hasPlatClaim(token({ plat: false })), false);
});

test("a malformed token is refused", () => {
  assert.equal(hasPlatClaim("not-a-jwt"), false);
});

test("token identity reads sub and email", () => {
  assert.deepEqual(tokenIdentity(token({ sub: "user-1", email: "ops@example.test" })), {
    sub: "user-1",
    email: "ops@example.test",
  });
  assert.equal(tokenIdentity("not-a-jwt"), null);
});
