import { describe, it } from "node:test";
import assert from "node:assert/strict";
import jsQRModule from "jsqr";
import { buildQrMatrix, generateQrSvg, type QrEcc, type QrMatrix } from "./qr-svg.ts";

// jsqr ships CJS; under the node ESM loader the function arrives as the
// default export or on .default depending on the interop path.
const jsQR =
  typeof jsQRModule === "function"
    ? jsQRModule
    : ((jsQRModule as { default?: typeof jsQRModule }).default ??
      (() => {
        throw new Error("jsqr loaded without a callable export");
      })) as (
      data: Uint8ClampedArray,
      width: number,
      height: number,
    ) => { data: string } | null;

/**
 * Rasterize the matrix the way a scanner sees it — square black modules on a
 * white field with the quiet zone rendered — and run a real decoder over the
 * pixels. This is the end-to-end scannability guarantee: no decode, no pass.
 */
function rasterize(m: QrMatrix, scale = 8) {
  const full = (m.modules.length + m.quietZone * 2) * scale;
  const rgba = new Uint8ClampedArray(full * full * 4).fill(255);
  m.modules.forEach((row, r) =>
    row.forEach((dark, c) => {
      if (!dark) return;
      for (let dy = 0; dy < scale; dy++) {
        for (let dx = 0; dx < scale; dx++) {
          const i =
            (((r + m.quietZone) * scale + dy) * full + (c + m.quietZone) * scale + dx) * 4;
          rgba[i] = rgba[i + 1] = rgba[i + 2] = 0;
        }
      }
    }),
  );
  return { rgba, size: full };
}

function decode(text: string, opts?: { ecc?: QrEcc; quietZone?: number }): string {
  const { rgba, size } = rasterize(buildQrMatrix(text, opts));
  const out = jsQR(rgba, size, size);
  assert.ok(out, `decoder could not read symbol for: ${text}`);
  return out.data;
}

/** Matrix side length pins the ISO version: side = version*4 + 17. */
function sideOf(text: string): number {
  return buildQrMatrix(text).modules.length;
}

const PORTAL_URL = "https://connect.syntropy.com.ng/p/campus-hub?code=B7K49-MP2X5";
// 95 chars. With the old V5-M block table this payload produced a corrupt
// symbol, and printed portal URLs routinely land in these length ranges.
const LONG_PORTAL_URL =
  "https://connect.syntropy.com.ng/p/very-long-tenant-slug-hotspot-zone?code=VERYLONGCODE123456789";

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
    const svg = generateQrSvg(PORTAL_URL, { size: 96, ecc: "M" });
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
    const v6Svg = generateQrSvg(LONG_PORTAL_URL); // lands on V6, not the broken V5-M
    const v1ViewBox = v1Svg.match(/viewBox="0 0 (\d+)/)?.[1];
    const v6ViewBox = v6Svg.match(/viewBox="0 0 (\d+)/)?.[1];
    assert.ok(
      Number(v1ViewBox) < Number(v6ViewBox),
      `Expected V1 size (${v1ViewBox}) to be less than V6 size (${v6ViewBox})`,
    );
  });

  it("defaults to the ISO 18004 quiet zone of 4 modules", () => {
    const svg = generateQrSvg("A");
    // V1 matrix is 21 modules; viewBox must be 21 + 2*4 = 29.
    assert.match(svg, /viewBox="0 0 29 29"/);
  });
});

describe("generateQrSvg scannability (jsQR decode round-trips)", () => {
  it("decodes the printed portal URL at ECC M", () => {
    assert.equal(decode(PORTAL_URL), PORTAL_URL);
  });

  it("decodes at ECC L (format info used to claim M, making L symbols unreadable)", () => {
    assert.equal(decode(PORTAL_URL, { ecc: "L" }), PORTAL_URL);
  });

  it("decodes long portal payloads that previously hit the corrupt V5-M shape", () => {
    assert.equal(decode(LONG_PORTAL_URL), LONG_PORTAL_URL);
  });

  it("decodes the gateway login URL", () => {
    const url = "http://10.10.0.1/login?code=B7K49MP2X5";
    assert.equal(decode(url), url);
  });

  it("decodes bare code-only payloads", () => {
    assert.equal(decode("B7K49MP2X5"), "B7K49MP2X5");
  });

  it("decodes every block layout the version table carries", () => {
    const cases: Array<[string, number]> = [
      // 52 chars -> V4-M, 2 blocks of 32
      ["https://connect.syntropy.com.ng/p/ab?code=ABCDEFGHJK", 33],
      // 67 chars -> V5-M, 2 blocks of 43 (the reworked row)
      ["https://connect.syntropy.com.ng/p/long-hotspot-zone?code=ABCDEFGHJK", 37],
      // 95 chars -> V6-M, 4 blocks of 27
      [LONG_PORTAL_URL, 41],
    ];
    for (const [payload, side] of cases) {
      assert.equal(sideOf(payload), side, `wrong version chosen for ${payload}`);
      assert.equal(decode(payload), payload);
    }
  });

  it("refuses payloads beyond version 6 capacity instead of emitting a broken symbol", () => {
    assert.throws(() => buildQrMatrix("x".repeat(107)));
  });
});
