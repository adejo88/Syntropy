import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { generateQrSvg } from "./qr-svg.ts";

describe("generateQrSvg", () => {
  it("encodes short voucher code into valid SVG", () => {
    const svg = generateQrSvg("SYN-ABCD1-23456");
    assert.match(svg, /^<svg/);
    assert.match(svg, /<\/svg>$/);
    assert.match(svg, /viewBox="0 0 \d+ \d+"/);
    assert.match(svg, /<path d="M/);
    assert.match(svg, /fill="#000000"/);
  });

  it("encodes standard portal URL with query parameters", () => {
    const url = "https://connect.syntropy.com.ng/p/campus-hub?code=B7K49-MP2X5";
    const svg = generateQrSvg(url, { size: 96, ecc: "M" });
    assert.match(svg, /width="96"/);
    assert.match(svg, /height="96"/);
    assert.match(svg, /viewBox="0 0 \d+ \d+"/);
    assert.match(svg, /aria-label="QR Code"/);
  });

  it("encodes local captive gateway URL", () => {
    const url = "http://10.10.0.1/login?code=B7K49MP2X5";
    const svg = generateQrSvg(url, { ecc: "L", quietZone: 4 });
    assert.match(svg, /viewBox="0 0 \d+ \d+"/);
  });

  it("respects custom colors and quiet zone", () => {
    const svg = generateQrSvg("TEST-1234", {
      color: "#0f766e",
      bgColor: "#f0fdfa",
      quietZone: 2,
    });
    assert.match(svg, /fill="#0f766e"/);
    assert.match(svg, /fill="#f0fdfa"/);
  });

  it("produces deterministic output for same input", () => {
    const a = generateQrSvg("SAME-PAYLOAD-123");
    const b = generateQrSvg("SAME-PAYLOAD-123");
    assert.equal(a, b);
  });

  it("scales matrix size according to payload length", () => {
    const v1Svg = generateQrSvg("A"); // short payload
    const v3Svg = generateQrSvg(
      "https://connect.syntropy.com.ng/p/very-long-tenant-slug-hotspot-zone?code=VERYLONGCODE123456789",
    );
    // V1 matrix has fewer modules than V3/V4
    const v1ViewBox = v1Svg.match(/viewBox="0 0 (\d+)/)?.[1];
    const v3ViewBox = v3Svg.match(/viewBox="0 0 (\d+)/)?.[1];
    assert.ok(
      Number(v1ViewBox) < Number(v3ViewBox),
      `Expected V1 size (${v1ViewBox}) to be less than V3 size (${v3ViewBox})`,
    );
  });
});
