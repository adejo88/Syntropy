import assert from "node:assert/strict";
import { test } from "node:test";
import { issueVoucherBatchSchema } from "./voucher.ts";

test("issueVoucherBatchSchema defaults max_redemptions to 1", () => {
  const parsed = issueVoucherBatchSchema.parse({
    package_id: "pkg-1",
    quantity: 10,
  });
  assert.equal(parsed.max_redemptions, 1);
});

test("issueVoucherBatchSchema accepts seats on the code from 1 to 10000", () => {
  const parsed = issueVoucherBatchSchema.parse({
    package_id: "pkg-1",
    quantity: 2,
    max_redemptions: 3,
  });
  assert.equal(parsed.max_redemptions, 3);
});

test("issueVoucherBatchSchema rejects max_redemptions outside 1–10000", () => {
  assert.equal(
    issueVoucherBatchSchema.safeParse({
      package_id: "pkg-1",
      quantity: 1,
      max_redemptions: 0,
    }).success,
    false,
  );
  assert.equal(
    issueVoucherBatchSchema.safeParse({
      package_id: "pkg-1",
      quantity: 1,
      max_redemptions: 10001,
    }).success,
    false,
  );
});
