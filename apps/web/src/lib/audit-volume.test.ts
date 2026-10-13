import assert from "node:assert/strict";
import test from "node:test";
import { buildAuditBuckets } from "./audit-volume.ts";

const window = { from: "2026-10-01T00:00:00.000Z", to: "2026-10-08T00:00:00.000Z", hours: 168 };

test("includes empty buckets and accounts for each known outcome across the window boundaries", () => {
  const buckets = buildAuditBuckets([
    { created_at: window.from },
    { created_at: "2026-10-01T05:59:59.999Z", outcome: "denied" },
    { created_at: "2026-10-01T06:00:00.000Z", outcome: "failure" },
    { created_at: window.to, outcome: "success" },
    { created_at: "2026-09-30T23:59:59.999Z", outcome: "success" },
    { created_at: "2026-10-08T00:00:00.001Z", outcome: "denied" },
    { created_at: "invalid", outcome: "failure" },
  ], window);
  assert.equal(buckets.length, 28);
  assert.deepEqual(buckets[0], { time: Date.parse(window.from), success: 1, denied: 1, failure: 0 });
  assert.equal(buckets[1].failure, 1);
  assert.equal(buckets.at(-1)?.success, 1);
  assert.equal(buckets.reduce((sum, bucket) => sum + bucket.success + bucket.denied + bucket.failure, 0), 4);
  assert.equal(buckets[2].success + buckets[2].denied + buckets[2].failure, 0);
});

test("adapts granularity for hour, day, week, and month ranges without changing totals", () => {
  for (const [hours, count] of [[1, 12], [24, 24], [168, 28], [720, 30]]) {
    const from = window.from;
    const to = new Date(Date.parse(from) + hours * 3_600_000).toISOString();
    const buckets = buildAuditBuckets([{ created_at: from, outcome: "success" }], { from, to, hours });
    assert.equal(buckets.length, count);
    assert.equal(buckets.reduce((sum, bucket) => sum + bucket.success, 0), 1);
  }
});
