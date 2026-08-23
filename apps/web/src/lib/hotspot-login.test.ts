import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { test } from "node:test";
import {
  allowedHotspotLogin,
  buildHotspotLogin,
  decodeDestination,
  hotspotLoginFallback,
  mikrotikChapPassword,
  nasStatusURL,
  resolveHotspotLogin,
  safeDestination,
} from "./hotspot-login.ts";

test("allows RFC1918 and built-in NAS names", () => {
  for (const u of [
    "http://10.10.0.1/login",
    "http://192.168.88.1/login",
    "http://login.hotspot/login",
    "http://hotspot.local/login",
    "http://172.16.0.1/login?dst=1",
  ]) {
    assert.equal(allowedHotspotLogin(u), true, u);
  }
});

test("rejects public hosts and sibling .wifi names", () => {
  for (const u of [
    "https://evil.example/login",
    "http://shop.wifi/login",
    "http://evil.wifi/login",
    "javascript:alert(1)",
    "",
  ]) {
    assert.equal(allowedHotspotLogin(u), false, u);
  }
});

test("allows only the router dns-name, not *.wifi", () => {
  assert.equal(allowedHotspotLogin("http://shop.wifi/login", ["shop.wifi"]), true);
  assert.equal(allowedHotspotLogin("http://SHOP.WIFI/login", ["shop.wifi"]), true);
  assert.equal(allowedHotspotLogin("http://evil.wifi/login", ["shop.wifi"]), false);
  assert.equal(
    allowedHotspotLogin("http://shop.wifi/login", ["http://shop.wifi/login"]),
    true,
  );
});

test("resolves captive link-login then configured fallback", () => {
  const hosts = ["shop.wifi"];
  const fallback = hotspotLoginFallback("shop.wifi", "http://10.10.0.1/login");
  assert.equal(fallback, "http://shop.wifi/login");
  assert.equal(
    resolveHotspotLogin("http://shop.wifi/login", hosts, fallback),
    "http://shop.wifi/login",
  );
  assert.equal(
    resolveHotspotLogin("https://evil.example/steal", hosts, fallback),
    fallback,
  );
  assert.equal(resolveHotspotLogin("", hosts, fallback), fallback);
});

test("falls back to the built-in NAS login URL when router config is empty", () => {
  const fallback = hotspotLoginFallback(null, null);
  assert.equal(fallback, "http://login.hotspot/login");
  assert.equal(
    resolveHotspotLogin("", [], fallback),
    "http://login.hotspot/login",
  );
});

test("safeDestination keeps http(s) URLs and drops everything else", () => {
  assert.equal(safeDestination("https://news.example/article"), "https://news.example/article");
  assert.equal(safeDestination("http://example.org"), "http://example.org");
  assert.equal(safeDestination("javascript:alert(1)"), "");
  assert.equal(safeDestination("data:text/html,x"), "");
  assert.equal(safeDestination("not a url"), "");
  assert.equal(safeDestination(""), "");
  assert.equal(safeDestination(null), "");
});

test("decodeDestination undoes link-orig-esc double encoding", () => {
  assert.equal(
    decodeDestination("http%3A%2F%2Fcaptive.apple.com%2Fhotspot-detect.html"),
    "http://captive.apple.com/hotspot-detect.html",
  );
  assert.equal(
    decodeDestination("http://captive.apple.com/hotspot-detect.html"),
    "http://captive.apple.com/hotspot-detect.html",
  );
  assert.equal(decodeDestination("javascript:alert(1)"), "");
  assert.equal(decodeDestination(""), "");
  assert.equal(decodeDestination(null), "");
});

test("decodeDestination drops the Gate origin so post-login is not walled garden", () => {
  assert.equal(
    decodeDestination("https://gate.example/p/shop", "https://gate.example"),
    "",
  );
  assert.equal(
    decodeDestination(
      "https://gate.example/p/shop?mac=aa",
      "https://gate.example",
    ),
    "",
  );
  assert.equal(
    decodeDestination(
      "http://captive.apple.com/hotspot-detect.html",
      "https://gate.example",
    ),
    "http://captive.apple.com/hotspot-detect.html",
  );
});

function expectedChap(id: string, password: string, challenge: string): string {
  return createHash("md5")
    .update(id + password + challenge, "latin1")
    .digest("hex");
}

test("mikrotikChapPassword matches RouterOS hexMD5(chap-id + password + challenge)", () => {
  const id = "\x01";
  const password = "secret";
  const challenge = "challenge";
  assert.equal(
    mikrotikChapPassword(id, password, challenge),
    expectedChap(id, password, challenge),
  );
  assert.equal(
    mikrotikChapPassword("\x01", "Z629N-5KQUM", "xyz"),
    expectedChap("\x01", "Z629N-5KQUM", "xyz"),
  );
});

test("buildHotspotLogin omits popup and uses PAP when chap is absent", () => {
  const r = buildHotspotLogin({
    target: "http://login.hotspot/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    dst: "http://captive.apple.com/hotspot-detect.html",
  });
  assert.equal(r.action, "http://login.hotspot/login");
  assert.equal(r.fields.username, "e_abc");
  assert.equal(r.fields.password, "Z629N-5KQUM");
  assert.equal(r.fields.dst, "http://captive.apple.com/hotspot-detect.html");
  assert.equal(r.fields.popup, undefined);
});

test("buildHotspotLogin hashes password when chap-id and challenge are present", () => {
  const r = buildHotspotLogin({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    chapId: "\x01",
    chapChallenge: "xyz",
  });
  assert.equal(
    r.fields.password,
    mikrotikChapPassword("\x01", "Z629N-5KQUM", "xyz"),
  );
  assert.equal(r.fields.username, "e_abc");
  assert.equal(r.fields["chap-id"], "\x01");
  assert.equal(r.fields["chap-challenge"], "xyz");
});

test("buildHotspotLogin ignores leftover MikroTik placeholders for chap", () => {
  const r = buildHotspotLogin({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "plain",
    chapId: "$(chap-id)",
    chapChallenge: "$(chap-challenge)",
  });
  assert.equal(r.fields.password, "plain");
});

test("buildHotspotLogin drops double-encoded dst and Gate origin", () => {
  const encoded = buildHotspotLogin({
    target: "http://login.hotspot/login",
    username: "e_abc",
    password: "x",
    dst: "http%3A%2F%2Fcaptive.apple.com%2Fhotspot-detect.html",
  });
  assert.equal(encoded.fields.dst, "http://captive.apple.com/hotspot-detect.html");
  const gate = buildHotspotLogin({
    target: "http://login.hotspot/login",
    username: "e_abc",
    password: "x",
    dst: "https://gate.example/p/shop",
    portalOrigin: "https://gate.example",
  });
  assert.equal(gate.fields.dst, "http://login.hotspot/status");
});

test("nasStatusURL is the hotspot status page on the same NAS", () => {
  assert.equal(nasStatusURL("http://10.10.0.1/login"), "http://10.10.0.1/status");
  assert.equal(
    nasStatusURL("http://login.hotspot/login?dst=1"),
    "http://login.hotspot/status",
  );
});

test("buildHotspotLogin keeps a space chap-id (RouterOS binary octet)", () => {
  const r = buildHotspotLogin({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    chapId: " ",
    chapChallenge: "xyz",
  });
  assert.equal(r.fields["chap-id"], " ");
  assert.equal(
    r.fields.password,
    mikrotikChapPassword(" ", "Z629N-5KQUM", "xyz"),
  );
});
