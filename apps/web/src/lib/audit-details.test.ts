import assert from "node:assert/strict";
import test from "node:test";
import {
  auditChanges,
  auditMetadata,
  auditTimestampUTC,
  formatAuditValue,
} from "./audit-details.ts";

test("redacts credentials recursively without losing masked investigative hints", () => {
  const metadata = {
    code_hint: "…1234",
    router_slug: "lobby",
    nested: { access_token: "secret", password: "secret" },
    entries: [{ pin: "1234" }],
    code: "PLAINTEXT",
    before: { api_key: "old" },
    after: { api_key: "new" },
  };
  const sanitized = auditMetadata({ metadata });
  assert.equal(sanitized.code_hint, "…1234");
  assert.equal(sanitized.router_slug, "lobby");
  assert.deepEqual(sanitized.nested, {
    access_token: "[redacted]",
    password: "[redacted]",
  });
  assert.deepEqual(sanitized.entries, [{ pin: "[redacted]" }]);
  assert.equal(sanitized.code, "[redacted]");
  assert.equal(JSON.stringify(sanitized).includes('"old"'), false);
  assert.equal(metadata.code, "PLAINTEXT", "does not mutate the API record");
});

test("compares only recorded changes, preserving explicit null versus missing values", () => {
  const changes = auditChanges({
    before: { name: "Old", active: true, removed: "x", same: 5 },
    after: { name: "New", active: false, added: null, same: 5 },
  });
  assert.deepEqual(changes, [
    { key: "name", before: "Old", after: "New" },
    { key: "active", before: true, after: false },
    { key: "removed", before: "x", after: undefined },
    { key: "added", before: undefined, after: null },
  ]);
  assert.deepEqual(auditChanges({ reason: "service_interruption" }), []);
});

test("renders financial evidence in naira and distinguishes missing values", () => {
  assert.match(formatAuditValue(125050, "amount_kobo"), /1,250\.50/);
  assert.equal(formatAuditValue(0, "count"), "0");
  assert.equal(formatAuditValue(false), "No");
  assert.equal(formatAuditValue(null), "None");
  assert.equal(formatAuditValue(undefined), "Not recorded");
  assert.equal(formatAuditValue(61, "extend_sec"), "61 seconds");
});

test("UTC timestamps retain database precision while normalizing timezone", () => {
  assert.equal(
    auditTimestampUTC("2026-10-09T14:07:09.370123+01:00"),
    "2026-10-09T13:07:09.370123Z",
  );
  assert.equal(
    auditTimestampUTC("2026-10-09T13:07:09.370123Z"),
    "2026-10-09T13:07:09.370123Z",
  );
});
