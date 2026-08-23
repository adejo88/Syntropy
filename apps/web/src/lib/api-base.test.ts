import assert from "node:assert/strict";
import { test } from "node:test";
import { resolveApiBase } from "./api-base.ts";

test("production build never falls back to localhost API", () => {
  assert.equal(resolveApiBase(undefined, "production"), "");
  assert.equal(resolveApiBase("same-origin", "production"), "");
  assert.equal(resolveApiBase("", "production"), "");
});

test("local process default is localhost when env is unset", () => {
  assert.equal(resolveApiBase(undefined, "development"), "http://localhost:8080");
});

test("absolute API origin is preserved", () => {
  assert.equal(
    resolveApiBase("https://syntropy.com.ng/", "production"),
    "https://syntropy.com.ng",
  );
});
