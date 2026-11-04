import assert from "node:assert/strict";
import test from "node:test";
import { matchRoute } from "./match.ts";

const id = "506a3ec4-2337-492c-9897-8a0d213bace8";

test("platform routes", () => {
  assert.deepEqual(matchRoute("/"), { name: "home" });
  assert.deepEqual(matchRoute("/orgs"), { name: "orgs" });
  assert.deepEqual(matchRoute("/fleet"), { name: "fleet" });
  assert.deepEqual(matchRoute("/fleet?status=apply_failed"), { name: "fleet" });
  assert.deepEqual(matchRoute(`/routers/${id}`), { name: "router", id });
  assert.deepEqual(matchRoute("/users"), { name: "users" });
  assert.deepEqual(matchRoute("/audit/"), { name: "audit" });
  assert.deepEqual(matchRoute("/health"), { name: "health" });
  assert.deepEqual(matchRoute("/plans"), { name: "plans" });
  assert.deepEqual(matchRoute("/activation-codes"), { name: "codes" });
  assert.deepEqual(matchRoute("/admins"), { name: "admins" });
  assert.deepEqual(matchRoute("/setup"), { name: "setup" });
  assert.deepEqual(matchRoute(`/orgs/${id}`), { name: "org", id });
  assert.deepEqual(matchRoute(`/orgs/${id}/subscription`), { name: "subscription", id });
  assert.deepEqual(matchRoute("/routers/not-a-uuid"), { name: "unknown" });
  assert.deepEqual(matchRoute("/admin"), { name: "unknown" });
  assert.deepEqual(matchRoute("/agent"), { name: "unknown" });
  assert.deepEqual(matchRoute("/constructor"), { name: "unknown" });
});
