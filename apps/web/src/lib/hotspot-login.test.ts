import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { test } from "node:test";
import {
  allowedHotspotLogin,
  codeFromCarriedUrl,
  buildHotspotConnectHref,
  buildHotspotLogin,
  decodeDestination,
  hotspotConnectURL,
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

test("auto-POST prefers this router's own DNS-free gateway IP", () => {
  const hosts = ["shop.wifi"];
  for (const [gw, want] of [
    ["10.20.3.1", "http://10.20.3.1/login"],
    ["10.54.0.1", "http://10.54.0.1/login"],
    ["10.10.0.1", "http://10.10.0.1/login"],
  ] as const) {
    const fallback = hotspotLoginFallback({ hotspot_gateway_ip: gw });
    assert.equal(fallback, want, gw);
    // The IP-form target wins over the dns-name link-login: the auto-POST
    // must not depend on the client resolving the NAS name (2026-10-05 bench).
    assert.equal(resolveHotspotLogin("http://shop.wifi/login", hosts, fallback), want);
    assert.equal(resolveHotspotLogin("https://evil.example/steal", hosts, fallback), want);
    assert.equal(resolveHotspotLogin("", hosts, fallback), want);
  }
});

test("never guesses another router's subnet", () => {
  // A 10.20.x router must not be sent to 10.10.0.1 just because the API did
  // not know its gateway: the router's own link-login is the right target.
  for (const info of [
    null,
    undefined,
    {},
    { hotspot_gateway_ip: "" },
    { hotspot_gateway_ip: "8.8.8.8" },
    { hotspot_gateway_ip: "not-an-ip" },
    { hotspot_login_base_url: "http://10.10.0.1/login" },
  ]) {
    assert.equal(hotspotLoginFallback(info), null, JSON.stringify(info));
  }
  assert.equal(
    resolveHotspotLogin("http://10.20.3.1/login", [], null),
    "http://10.20.3.1/login",
  );
  assert.equal(
    resolveHotspotLogin("http://shop.wifi/login", ["shop.wifi"], null),
    "http://shop.wifi/login",
  );
  assert.equal(resolveHotspotLogin("https://evil.example/login", [], null), null);
  assert.equal(resolveHotspotLogin("", [], null), null);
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

test("buildHotspotLogin always uses PAP plaintext even if chap params are present", () => {
  const r = buildHotspotLogin({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    chapId: "\x01",
    chapChallenge: "xyz",
  });
  assert.equal(r.fields.password, "Z629N-5KQUM");
  assert.equal(r.fields.username, "e_abc");
  assert.equal(r.fields["chap-id"], undefined);
  assert.equal(r.fields["chap-challenge"], undefined);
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
  assert.equal(r.fields["chap-id"], undefined);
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
  assert.equal(gate.fields.dst, "");
});

test("decodeDestination drops NAS login/status/connect and preserves captive probes for native OS dismissal", () => {
  assert.equal(decodeDestination("http://main.wifi/connect.html"), "");
  assert.equal(decodeDestination("http://main.wifi/login"), "");
  assert.equal(decodeDestination("http://main.wifi/status"), "");
  assert.equal(
    decodeDestination("http://connectivitycheck.gstatic.com/generate_204"),
    "http://connectivitycheck.gstatic.com/generate_204",
  );
  assert.equal(
    decodeDestination("http://captive.apple.com/hotspot-detect.html"),
    "http://captive.apple.com/hotspot-detect.html",
  );
});

test("buildHotspotLogin sends no dst when the destination did not survive", () => {
  const r = buildHotspotLogin({
    target: "http://main.wifi/login",
    username: "e_abc",
    password: "x",
  });
  assert.equal(r.fields.dst, "");
});

test("buildHotspotLogin preserves captive probe destination and never routes to stats page", () => {
  const r = buildHotspotLogin({
    target: "http://main.wifi/login",
    username: "e_abc",
    password: "x",
    portalOrigin: "https://gate.example",
    slug: "shop",
    dst: "http://connectivitycheck.gstatic.com/generate_204",
  });
  assert.equal(r.fields.dst, "http://connectivitycheck.gstatic.com/generate_204");

  const fallback = buildHotspotLogin({
    target: "http://main.wifi/login",
    username: "e_abc",
    password: "x",
    portalOrigin: "https://gate.example",
    slug: "shop",
  });
  assert.equal(fallback.fields.dst, "");
});

test("nasStatusURL is the hotspot status page on the same NAS", () => {
  assert.equal(nasStatusURL("http://10.10.0.1/login"), "http://10.10.0.1/status");
  assert.equal(
    nasStatusURL("http://login.hotspot/login?dst=1"),
    "http://login.hotspot/status",
  );
});

test("hotspotConnectURL is the NAS html-directory connect page", () => {
  assert.equal(
    hotspotConnectURL("http://10.10.0.1/login"),
    "http://10.10.0.1/connect.html",
  );
  assert.equal(
    hotspotConnectURL("http://login.hotspot/login?dst=1"),
    "http://login.hotspot/connect.html",
  );
});

test("buildHotspotConnectHref navigates to connect.html with PAP query", () => {
  const href = buildHotspotConnectHref({
    target: "http://login.hotspot/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    dst: "http://captive.apple.com/hotspot-detect.html",
  });
  const u = new URL(href);
  assert.equal(u.pathname, "/connect.html");
  assert.equal(u.searchParams.get("username"), "e_abc");
  assert.equal(u.searchParams.get("password"), "Z629N-5KQUM");
  assert.equal(
    u.searchParams.get("dst"),
    "http://captive.apple.com/hotspot-detect.html",
  );
});

test("buildHotspotConnectHref omits dst so the NAS falls back to its own link-orig", () => {
  const href = buildHotspotConnectHref({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "x",
    dst: "https://gate.example/p/shop",
    portalOrigin: "https://gate.example",
  });
  const u = new URL(href);
  assert.equal(u.pathname, "/connect.html");
  assert.equal(u.searchParams.get("dst"), null);
});

test("buildHotspotLogin never sends a space chap-id as CHAP", () => {
  const r = buildHotspotLogin({
    target: "http://10.10.0.1/login",
    username: "e_abc",
    password: "Z629N-5KQUM",
    chapId: " ",
    chapChallenge: "xyz",
  });
  assert.equal(r.fields.password, "Z629N-5KQUM");
  assert.equal(r.fields["chap-id"], undefined);
});

test("codeFromCarriedUrl recovers a scanned voucher code from a carried dst", () => {
  // Router re-delivery: the QR's full URL arrives as the dst/link-orig value.
  assert.equal(
    codeFromCarriedUrl("https://connect.syntropy.com.ng/p/shop?code=B7K49MP2X5"),
    "B7K49MP2X5",
  );
  // Double-encoded $(link-orig-esc) form.
  assert.equal(
    codeFromCarriedUrl(
      encodeURIComponent("http://10.10.0.1/login?code=AB23CD45EF"),
    ),
    "AB23CD45EF",
  );
  assert.equal(codeFromCarriedUrl("https://example.com/other?x=1"), "");
  assert.equal(codeFromCarriedUrl(""), "");
  assert.equal(codeFromCarriedUrl(null), "");
});
