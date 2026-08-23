import assert from "node:assert/strict";
import { test } from "node:test";
import {
  captiveStateUrl,
  getCaptiveState,
  parseCaptiveState,
} from "./validation/captive.ts";

function stubFetch(status: number, payload: unknown, capture?: { url?: string; init?: RequestInit }) {
  return (async (input: RequestInfo | URL, init?: RequestInit) => {
    if (capture) {
      capture.url = String(input);
      capture.init = init;
    }
    return new Response(JSON.stringify(payload), {
      status,
      headers: { "Content-Type": "application/captive-portal+json" },
    });
  }) as typeof fetch;
}

test("builds RFC 8910 discovery URLs", () => {
  assert.equal(
    captiveStateUrl("https://gate.example.com/", "lab-gate"),
    "https://gate.example.com/v1/captive/lab-gate",
  );
  assert.equal(
    captiveStateUrl("https://gate.example.com", "lab-gate", "AA-BB-CC-DD-EE-FF"),
    "https://gate.example.com/v1/captive/lab-gate?mac=AA-BB-CC-DD-EE-FF",
  );
  // mac is percent-encoded so colon forms survive the query string
  assert.equal(
    captiveStateUrl("http://localhost:8080", "shop", "aa:bb:cc:dd:ee:ff"),
    "http://localhost:8080/v1/captive/shop?mac=aa%3Abb%3Acc%3Add%3Aee%3Aff",
  );
});

test("maps full online state document field-by-field", async () => {
  const doc = {
    captive: false,
    "user-portal-url": "https://gate.example.com/p/shop",
    "can-extend-session": true,
    "seconds-remaining": 3600,
    "bytes-remaining": 1073741824,
  };
  const capture: { url?: string; init?: RequestInit } = {};
  const state = await getCaptiveState("/v1/captive/shop?mac=1", stubFetch(200, doc, capture));
  assert.equal(state.captive, false);
  assert.equal(state["user-portal-url"], "https://gate.example.com/p/shop");
  assert.equal(state["can-extend-session"], true);
  assert.equal(state["seconds-remaining"], 3600);
  assert.equal(state["bytes-remaining"], 1073741824);
  assert.match(capture.init?.headers?.["Accept"] as string, /application\/captive-portal\+json/);
});

test("keeps 64-bit-scale bytes-remaining intact through parsing (display only)", async () => {
  // Number.MAX_SAFE_INTEGER = 2^53 - 1 — beyond any int32 cap; must not be mangled.
  const big = Number.MAX_SAFE_INTEGER;
  const state = await getCaptiveState("/x", stubFetch(200, {
    captive: false,
    "seconds-remaining": 60,
    "bytes-remaining": big,
  }));
  assert.equal(state["bytes-remaining"], big);
});

test("omitted optional fields stay absent for uncapped sessions", async () => {
  const state = await getCaptiveState("/x", stubFetch(200, {
    captive: false,
    "can-extend-session": true,
    "seconds-remaining": 45,
  }));
  assert.ok(!("bytes-remaining" in state));
});

test("throws on non-200 and malformed payloads", async () => {
  await assert.rejects(getCaptiveState("/x", stubFetch(500, {})), /captive 500/);
  await assert.rejects(getCaptiveState("/x", stubFetch(200, { captive: "yes" })), /invalid payload/);
  await assert.rejects(getCaptiveState("/x", stubFetch(200, { nope: true })), /invalid payload/);
});

test("parseCaptiveState accepts captive-only docs and rejects wrong types", () => {
  assert.deepEqual(parseCaptiveState({ captive: true }), { captive: true });
  assert.equal(parseCaptiveState({ captive: "yes" }), null);
  assert.equal(parseCaptiveState(null), null);
  assert.equal(parseCaptiveState(undefined), null);
});
