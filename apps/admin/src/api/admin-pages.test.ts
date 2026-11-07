import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";

const appRoot = path.resolve(import.meta.dirname, "../../../web/src/app");
const adminRoot = path.join(appRoot, "(admin)/admin");

const kept = [
  "page.tsx",
  "layout.tsx",
  "agents/page.tsx",
  "audit/page.tsx",
  "branding/page.tsx",
  "customers/page.tsx",
  "customers/[id]/page.tsx",
  "entitlements/page.tsx",
  "packages/page.tsx",
  "payments/page.tsx",
  "pnl/page.tsx",
  "radius/radacct/page.tsx",
  "radius/radcheck/page.tsx",
  "routers/[id]/page.tsx",
  "routers/[id]/setup/page.tsx",
  "routers/new/page.tsx",
  "sessions/page.tsx",
  "settings/page.tsx",
  "sites/page.tsx",
  "vouchers/page.tsx",
  "vouchers/[id]/page.tsx",
];

test("the Next.js activation page is gone", () => {
  assert.equal(existsSync(path.join(adminRoot, "activation-codes/page.tsx")), false);
  const sidebar = readFileSync(
    path.resolve(import.meta.dirname, "../../../web/src/components/admin/app-sidebar.tsx"),
    "utf8",
  );
  assert.equal(sidebar.includes("/admin/activation-codes"), false);
});

test("other organization pages stay", () => {
  for (const rel of kept) {
    assert.equal(existsSync(path.join(adminRoot, rel)), true, rel);
  }
  assert.equal(existsSync(path.join(appRoot, "(agent)/agent/page.tsx")), true);
  assert.equal(existsSync(path.join(appRoot, "(portal)/layout.tsx")), true);
  assert.equal(existsSync(path.join(appRoot, "(portal)/p/[slug]/page.tsx")), true);
});
