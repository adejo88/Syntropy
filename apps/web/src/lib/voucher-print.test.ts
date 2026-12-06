import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildPremiumVoucherPrintHTML,
  formatCompactExpiry,
  groupVoucherCode,
  resolveQrPayload,
  voucherFootnote,
  voucherIssuerName,
} from "./voucher-print.ts";

test("formatCompactExpiry converts verbose strings to compact non-wrapping labels", () => {
  assert.equal(formatCompactExpiry("90 days from issue"), "Exp 90d");
  assert.equal(formatCompactExpiry("90 days"), "Exp 90d");
  assert.equal(formatCompactExpiry("30 days"), "Exp 30d");
  assert.equal(formatCompactExpiry("24 hours"), "Exp 24h");
  assert.equal(formatCompactExpiry(undefined), "Exp 90d");
  assert.equal(formatCompactExpiry(""), "Exp 90d");
  assert.equal(formatCompactExpiry("Valid 90d"), "Valid 90d");
  assert.equal(formatCompactExpiry("Exp 90d"), "Exp 90d");
  assert.equal(formatCompactExpiry("2027-01-03"), "Exp 03/01/27");
});

test("groupVoucherCode groups 10 chars as 5-5", () => {
  assert.equal(groupVoucherCode("AB12CD34EF"), "AB12C-D34EF");
});

test("groupVoucherCode groups a prefixed 12-char code in fours", () => {
  assert.equal(groupVoucherCode("SS1939546808"), "SS19-3954-6808");
});

test("groupVoucherCode leaves short and odd-length codes ungrouped", () => {
  assert.equal(groupVoucherCode("AB12"), "AB12");
  assert.equal(groupVoucherCode("ABC1234"), "ABC1234");
});

test("groupVoucherCode ignores dashes already in the input", () => {
  assert.equal(groupVoucherCode("ss19-3954-6808"), "SS19-3954-6808");
});

test("voucherFootnote states seats on the code separately from simultaneous online devices", () => {
  assert.equal(
    voucherFootnote({ shared_users: 1, max_redemptions: 1 }),
    "1 device online at a time · 1 device can use this code",
  );
  assert.equal(
    voucherFootnote({ shared_users: 4, max_redemptions: 25 }),
    "4 online at the same time · 25 devices can use this code",
  );
  assert.equal(voucherFootnote({ shared_users: 3 }), "3 online at the same time");
  assert.equal(voucherFootnote({ shared_users: 1 }), "1 device online at a time");
  assert.equal(voucherFootnote({ max_redemptions: 1 }), "1 device can use this code");
  assert.equal(voucherFootnote({ max_redemptions: 3 }), "3 devices can use this code");
  assert.equal(voucherFootnote({}), "Wi‑Fi access");
});

test("resolveQrPayload resolves portal URL with slug and code", () => {
  const url = resolveQrPayload("B7K49MP2X5", {
    portalBaseUrl: "https://connect.syntropy.com.ng",
    slug: "ikeja-cafe",
  });
  assert.equal(
    url,
    "https://connect.syntropy.com.ng/p/ikeja-cafe?code=B7K49MP2X5",
  );
});

test("resolveQrPayload resolves gateway IP direct login", () => {
  const url = resolveQrPayload("B7K49MP2X5", {
    qrTarget: "gateway",
    gatewayIp: "10.5.50.1",
  });
  assert.equal(url, "http://10.5.50.1/login?code=B7K49MP2X5");
});

test("resolveQrPayload returns raw code for code-only target", () => {
  const payload = resolveQrPayload("B7K49MP2X5", {
    qrTarget: "code-only",
  });
  assert.equal(payload, "B7K49MP2X5");
});

test("resolveQrPayload degrades portal target to a bare code when no slug is known", () => {
  // An orphaned root URL (`?code=` with no /p/<slug> path) is scannable but
  // lands on a route nothing serves — the bare code is the honest fallback.
  const payload = resolveQrPayload("B7K49MP2X5", {
    portalBaseUrl: "https://connect.syntropy.com.ng",
  });
  assert.equal(payload, "B7K49MP2X5");
});

test("printed card uses default a4-compact-24 layout with QR code and grouped code", () => {
  const html = buildPremiumVoucherPrintHTML([
    {
      code: "SS1939546808",
      price_kobo: 20000,
      shared_users: 2,
      max_redemptions: 5,
    },
  ]);
  assert.ok(html.includes("SS19-3954-6808"));
  assert.ok(html.includes("2 online at the same time · 5 devices can use this code"));
  assert.ok(html.includes("card-compact-24"));
  assert.ok(html.includes("grid-a4-compact-24"));
  assert.ok(html.includes("SCAN TO GO"));
  assert.ok(html.includes("<svg")); // QR code SVG included
  assert.ok(!html.includes('<div class="c-barcode">')); // Barcode hidden by default in compact
});

test("printed card supports roll-58-eco layout", () => {
  const html = buildPremiumVoucherPrintHTML(
    [
      {
        code: "B7K49MP2X5",
        price_kobo: 50000,
        package_name: "1-Day Unlimited",
      },
    ],
    { layout: "roll-58-eco" },
  );
  assert.ok(html.includes("card-roll-58-eco"));
  assert.ok(html.includes("58mm auto"));
  assert.ok(html.includes("1-Day Unlimited"));
  assert.ok(html.includes("<svg"));
});

test("printed card respects showQr=false and showBarcode=true", () => {
  const html = buildPremiumVoucherPrintHTML(
    [
      {
        code: "B7K49MP2X5",
        price_kobo: 50000,
      },
    ],
    { showQr: false, showBarcode: true },
  );
  assert.ok(!html.includes("SCAN TO GO"));
  assert.ok(html.includes("c-barcode"));
});

test("copies parameter multiplies cards correctly", () => {
  const html = buildPremiumVoucherPrintHTML(
    [
      {
        code: "B7K49MP2X5",
        price_kobo: 50000,
      },
    ],
    { copies: 3 },
  );
  const count = (html.match(/class="card card-compact-24"/g) || []).length;
  assert.equal(count, 3);
});

test("voucherIssuerName uses the organisation name and falls back to Syntropy", () => {
  assert.equal(voucherIssuerName("UCL Bauchi Park"), "UCL Bauchi Park");
  assert.equal(voucherIssuerName("  Cafe WiFi  "), "Cafe WiFi");
  assert.equal(voucherIssuerName(undefined), "Syntropy");
  assert.equal(voucherIssuerName(""), "Syntropy");
  assert.equal(voucherIssuerName("   "), "Syntropy");
});

test("printed card shows the organisation name as issuer, not the SaaS brand", () => {
  const html = buildPremiumVoucherPrintHTML(
    [
      {
        code: "B7K49MP2X5",
        price_kobo: 50000,
      },
    ],
    { brand: "UCL Bauchi Park" },
  );
  assert.ok(html.includes("UCL Bauchi Park"));
  assert.equal((html.match(/class="c-brand">UCL Bauchi Park</g) || []).length, 1);
  assert.equal((html.match(/class="c-brand">Syntropy</g) || []).length, 0);
});

test("printed card falls back to Syntropy when organisation name is blank", () => {
  const html = buildPremiumVoucherPrintHTML(
    [
      {
        code: "B7K49MP2X5",
        price_kobo: 50000,
      },
    ],
    { brand: "   " },
  );
  assert.ok(html.includes('class="c-brand">Syntropy<'));
});
