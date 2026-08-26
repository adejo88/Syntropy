import assert from "node:assert/strict";
import { test } from "node:test";
import {
  formatBytes,
  formatDurationDetailed,
  formatTimeComponents,
} from "./session-stats-format.ts";

test("formatDurationDetailed formats seconds, minutes, hours and days correctly", () => {
  assert.equal(formatDurationDetailed(0), "0s");
  assert.equal(formatDurationDetailed(45), "45s");
  assert.equal(formatDurationDetailed(120), "2m");
  assert.equal(formatDurationDetailed(3665), "1h 1m");
  assert.equal(formatDurationDetailed(90000), "1d 1h");
});

test("formatTimeComponents breaks down total seconds into HH:MM:SS", () => {
  const zero = formatTimeComponents(0);
  assert.deepEqual(zero, { days: 0, hours: 0, minutes: 0, seconds: 0 });

  const oneHour = formatTimeComponents(3665);
  assert.deepEqual(oneHour, { days: 0, hours: 1, minutes: 1, seconds: 5 });

  const twoDays = formatTimeComponents(172800 + 7200 + 180 + 42);
  assert.deepEqual(twoDays, { days: 2, hours: 2, minutes: 3, seconds: 42 });
});

test("formatBytes converts raw byte quantities to human readable units", () => {
  assert.equal(formatBytes(0), "—");
  assert.equal(formatBytes(null), "—");
  assert.equal(formatBytes(1024), "1 KB");
  assert.equal(formatBytes(1048576), "1.0 MB");
  assert.equal(formatBytes(1073741824), "1.0 GB");
  assert.equal(formatBytes(5368709120), "5.0 GB");
  assert.equal(formatBytes(10737418240), "10 GB");
});
