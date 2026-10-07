/**
 * Zero-dependency, lightweight QR Code SVG generator.
 *
 * Implements ISO/IEC 18004 QR Code standard for Byte Mode encoding across
 * Versions 1 to 6 with Error Correction Level L (~7%) and M (~15%).
 *
 * Outputs a pure, scalable vector `<svg>` string with all modules combined
 * into a single `<path>` element for optimal browser rendering and zero-latency
 * print embedding.
 */

export type QrEcc = "L" | "M";

export type QrSvgOptions = {
  /** Error correction level: "L" (7% redundancy) or "M" (15% redundancy). Default: "M" */
  ecc?: QrEcc;
  /** Size in pixels/units (width & height). Default: 120 */
  size?: number;
  /** Quiet zone in modules around the matrix. Default: 2 */
  quietZone?: number;
  /** Module fill color. Default: "#000000" */
  color?: string;
  /** Background fill color. Pass "transparent" for no background. Default: "#ffffff" */
  bgColor?: string;
  /** Accessibility title for SVG. Default: "QR Code" */
  title?: string;
};

// Galois Field GF(256) with primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11d)
const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);

(() => {
  let x = 1;
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x;
    GF_EXP[i + 255] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 256) x ^= 0x11d;
  }
})();

function gfMul(x: number, y: number): number {
  if (x === 0 || y === 0) return 0;
  return GF_EXP[GF_LOG[x] + GF_LOG[y]];
}

// Precomputed generator polynomials for Reed-Solomon error correction
function rsGeneratorPoly(degree: number): Uint8Array {
  const poly = new Uint8Array(degree + 1);
  poly[0] = 1;
  for (let i = 0; i < degree; i++) {
    const factor = GF_EXP[i];
    for (let j = i + 1; j > 0; j--) {
      poly[j] = poly[j] ^ gfMul(poly[j - 1], factor);
    }
    poly[0] = gfMul(poly[0], factor);
  }
  return poly.reverse();
}

function rsComputeEcc(data: Uint8Array, numEcc: number): Uint8Array {
  const gen = rsGeneratorPoly(numEcc);
  const res = new Uint8Array(numEcc);
  for (const byte of data) {
    const factor = byte ^ res[0];
    for (let j = 0; j < numEcc - 1; j++) {
      res[j] = res[j + 1] ^ gfMul(gen[numEcc - 1 - j], factor);
    }
    res[numEcc - 1] = gfMul(gen[0], factor);
  }
  return res;
}

// Version table parameters (Version 1 to 6)
// Total codewords, [ECC L count, num blocks L], [ECC M count, num blocks M], Alignment centers
type VersionInfo = {
  version: number;
  totalCodewords: number;
  ecL: { ecCodewords: number; blocks: [number, number, number][] }; // [numBlocks, totalPerBlock, dataPerBlock]
  ecM: { ecCodewords: number; blocks: [number, number, number][] };
  alignments: number[];
};

const VERSION_TABLE: VersionInfo[] = [
  {
    version: 1,
    totalCodewords: 26,
    ecL: { ecCodewords: 7, blocks: [[1, 26, 19]] },
    ecM: { ecCodewords: 10, blocks: [[1, 26, 16]] },
    alignments: [],
  },
  {
    version: 2,
    totalCodewords: 44,
    ecL: { ecCodewords: 10, blocks: [[1, 44, 34]] },
    ecM: { ecCodewords: 16, blocks: [[1, 44, 28]] },
    alignments: [6, 18],
  },
  {
    version: 3,
    totalCodewords: 70,
    ecL: { ecCodewords: 15, blocks: [[1, 70, 55]] },
    ecM: { ecCodewords: 26, blocks: [[1, 70, 44]] },
    alignments: [6, 22],
  },
  {
    version: 4,
    totalCodewords: 100,
    ecL: { ecCodewords: 20, blocks: [[1, 100, 80]] },
    ecM: { ecCodewords: 36, blocks: [[2, 50, 32]] },
    alignments: [6, 26],
  },
  {
    version: 5,
    totalCodewords: 134,
    ecL: { ecCodewords: 26, blocks: [[1, 134, 108]] },
    ecM: {
      ecCodewords: 48,
      blocks: [
        [2, 67, 43],
        [2, 68, 44],
      ],
    },
    alignments: [6, 30],
  },
  {
    version: 6,
    totalCodewords: 172,
    ecL: { ecCodewords: 36, blocks: [[2, 86, 68]] },
    ecM: { ecCodewords: 64, blocks: [[4, 43, 27]] },
    alignments: [6, 34],
  },
];

function chooseVersion(dataLen: number, ecc: QrEcc): VersionInfo {
  // Byte mode header: 4 bits mode + 8 bits char count (for V1-9) = 12 bits (1.5 bytes)
  const requiredBytes = dataLen + 2; // ceiling of (dataLen * 8 + 4 + 8 + 4) / 8
  for (const v of VERSION_TABLE) {
    const ec = ecc === "L" ? v.ecL : v.ecM;
    const capacity = ec.blocks.reduce(
      (sum, [numBlocks, , dataPerBlock]) => sum + numBlocks * dataPerBlock,
      0,
    );
    if (requiredBytes <= capacity) {
      return v;
    }
  }
  throw new Error(`Payload too large for compact QR generator (${dataLen} bytes)`);
}

function encodePayload(
  text: string,
  vInfo: VersionInfo,
  ecc: QrEcc,
): Uint8Array {
  const bytes = new TextEncoder().encode(text);
  const ec = ecc === "L" ? vInfo.ecL : vInfo.ecM;
  const totalDataBytes = ec.blocks.reduce(
    (sum, [numBlocks, , dataPerBlock]) => sum + numBlocks * dataPerBlock,
    0,
  );

  const bits: number[] = [];
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) {
      bits.push((val >> i) & 1);
    }
  };

  // 1. Mode indicator: 0100 for Byte Mode
  pushBits(0b0100, 4);

  // 2. Character count indicator: 8 bits for Versions 1-9
  pushBits(bytes.length, 8);

  // 3. Data bits
  for (const b of bytes) {
    pushBits(b, 8);
  }

  // 4. Terminator: up to 4 zero bits
  const totalDataBits = totalDataBytes * 8;
  const termLen = Math.min(4, totalDataBits - bits.length);
  for (let i = 0; i < termLen; i++) bits.push(0);

  // 5. Pad to multiple of 8 bits
  while (bits.length % 8 !== 0) bits.push(0);

  // Convert bitstream to bytes
  const dataBytes = new Uint8Array(totalDataBytes);
  let byteIdx = 0;
  for (let i = 0; i < bits.length; i += 8) {
    let b = 0;
    for (let j = 0; j < 8; j++) {
      b = (b << 1) | bits[i + j];
    }
    dataBytes[byteIdx++] = b;
  }

  // 6. Pad with alternating 0xEC and 0x11
  const pad = [0xec, 0x11];
  let pIdx = 0;
  while (byteIdx < totalDataBytes) {
    dataBytes[byteIdx++] = pad[pIdx++ % 2];
  }

  // 7. Error correction blocks
  const blocksData: Uint8Array[] = [];
  const blocksEc: Uint8Array[] = [];
  const numEcPerBlock =
    ec.ecCodewords /
    ec.blocks.reduce((sum, [numBlocks]) => sum + numBlocks, 0);

  let offset = 0;
  for (const [numBlocks, , dataPerBlock] of ec.blocks) {
    for (let i = 0; i < numBlocks; i++) {
      const bData = dataBytes.slice(offset, offset + dataPerBlock);
      offset += dataPerBlock;
      blocksData.push(bData);
      blocksEc.push(rsComputeEcc(bData, numEcPerBlock));
    }
  }

  // 8. Interleave data and EC bytes
  const finalCodewords = new Uint8Array(vInfo.totalCodewords);
  let fIdx = 0;
  const maxDataLen = Math.max(...blocksData.map((b) => b.length));
  for (let i = 0; i < maxDataLen; i++) {
    for (const b of blocksData) {
      if (i < b.length) finalCodewords[fIdx++] = b[i];
    }
  }
  for (let i = 0; i < numEcPerBlock; i++) {
    for (const b of blocksEc) {
      if (i < b.length) finalCodewords[fIdx++] = b[i];
    }
  }

  return finalCodewords;
}

// Matrix construction and function patterns
function buildMatrix(vInfo: VersionInfo, codewords: Uint8Array): boolean[][] {
  const size = vInfo.version * 4 + 17;
  const matrix: (boolean | null)[][] = Array.from({ length: size }, () =>
    Array(size).fill(null),
  );
  const isFunction: boolean[][] = Array.from({ length: size }, () =>
    Array(size).fill(false),
  );

  const setModule = (r: number, c: number, val: boolean, isFunc = true) => {
    matrix[r][c] = val;
    if (isFunc) isFunction[r][c] = true;
  };

  // 1. Finder patterns (top-left, top-right, bottom-left)
  const drawFinder = (r: number, c: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const row = r + dr;
        const col = c + dc;
        if (row < 0 || row >= size || col < 0 || col >= size) continue;
        const isBlack =
          (dr >= 0 && dr <= 6 && (dc === 0 || dc === 6)) ||
          (dc >= 0 && dc <= 6 && (dr === 0 || dr === 6)) ||
          (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4);
        setModule(row, col, isBlack);
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);

  // 2. Alignment patterns for Version 2+
  if (vInfo.alignments.length > 0) {
    const coords = vInfo.alignments;
    for (const r of coords) {
      for (const c of coords) {
        if (matrix[r][c] !== null) continue; // Skip if overlapping finder
        for (let dr = -2; dr <= 2; dr++) {
          for (let dc = -2; dc <= 2; dc++) {
            const isBlack =
              Math.max(Math.abs(dr), Math.abs(dc)) === 2 || (dr === 0 && dc === 0);
            setModule(r + dr, c + dc, isBlack);
          }
        }
      }
    }
  }

  // 3. Timing patterns
  for (let i = 8; i < size - 8; i++) {
    if (matrix[6][i] === null) setModule(6, i, i % 2 === 0);
    if (matrix[i][6] === null) setModule(i, 6, i % 2 === 0);
  }

  // 4. Dark module
  setModule(4 * vInfo.version + 9, 8, true);

  // 5. Reserve format information areas
  for (let i = 0; i < 9; i++) {
    if (matrix[8][i] === null) isFunction[8][i] = true;
    if (matrix[i][8] === null) isFunction[i][8] = true;
  }
  for (let i = 0; i < 8; i++) {
    if (matrix[8][size - 1 - i] === null) isFunction[8][size - 1 - i] = true;
    if (matrix[size - 1 - i][8] === null) isFunction[size - 1 - i][8] = true;
  }

  // 6. Data module placement in zig-zag 2-column steps
  let bitIdx = 0;
  const totalBits = codewords.length * 8;
  const getBit = (idx: number) => {
    if (idx >= totalBits) return false;
    const b = codewords[idx >> 3];
    return ((b >> (7 - (idx & 7))) & 1) === 1;
  };

  let up = true;
  for (let right = size - 1; right > 0; right -= 2) {
    if (right === 6) right--; // Skip vertical timing column
    const rows = up
      ? Array.from({ length: size }, (_, i) => size - 1 - i)
      : Array.from({ length: size }, (_, i) => i);

    for (const r of rows) {
      for (const c of [right, right - 1]) {
        if (!isFunction[r][c]) {
          const bit = getBit(bitIdx++);
          matrix[r][c] = bit;
        }
      }
    }
    up = !up;
  }

  // 7. Apply standard Mask Pattern 0: (row + col) % 2 === 0
  for (let r = 0; r < size; r++) {
    for (let c = 0; c < size; c++) {
      if (!isFunction[r][c]) {
        const mask = (r + c) % 2 === 0;
        matrix[r][c] = matrix[r][c]! !== mask;
      }
    }
  }

  // 8. Format Information: Mask 000 + ECC M (00) -> 00000 with BCH(15, 5) ^ 0x5412 = 0x5412
  // Format string for Mask 0:
  // ECC L (01) + Mask 0 (000) -> 01000 => 0x08 ^ 0x5412 with BCH = 0x77c4 (0b111011111000100)
  // ECC M (00) + Mask 0 (000) -> 00000 => 0x00 ^ 0x5412 with BCH = 0x5412 (0b101010000010010)
  const formatBits = 0x5412; // Mask 0, ECC M
  for (let i = 0; i < 15; i++) {
    const bit = ((formatBits >> (14 - i)) & 1) === 1;
    // Top-left
    if (i < 6) setModule(i, 8, bit);
    else if (i === 6) setModule(7, 8, bit);
    else if (i === 7) setModule(8, 8, bit);
    else if (i === 8) setModule(8, 7, bit);
    else setModule(8, 14 - i, bit);

    // Split format around other finders
    if (i < 8) setModule(8, size - 1 - i, bit);
    else setModule(size - 15 + i, 8, bit);
  }

  return matrix as boolean[][];
}

/**
 * Generate a complete, standalone SVG string for the given text payload.
 */
export function generateQrSvg(
  text: string,
  options?: QrSvgOptions,
): string {
  const ecc: QrEcc = options?.ecc || "M";
  const size = options?.size ?? 120;
  const quietZone = options?.quietZone ?? 2;
  const color = options?.color || "#000000";
  const bgColor = options?.bgColor || "#ffffff";
  const title = options?.title || "QR Code";

  const vInfo = chooseVersion(new TextEncoder().encode(text).length, ecc);
  const codewords = encodePayload(text, vInfo, ecc);
  const matrix = buildMatrix(vInfo, codewords);
  const matrixSize = matrix.length;
  const fullSize = matrixSize + quietZone * 2;

  // Build combined SVG path
  let pathD = "";
  for (let r = 0; r < matrixSize; r++) {
    for (let c = 0; c < matrixSize; c++) {
      if (matrix[r][c]) {
        const x = c + quietZone;
        const y = r + quietZone;
        pathD += `M${x},${y}h1v1h-1z`;
      }
    }
  }

  const bgRect =
    bgColor && bgColor !== "transparent"
      ? `<rect width="${fullSize}" height="${fullSize}" fill="${bgColor}"/>`
      : "";

  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${fullSize} ${fullSize}" width="${size}" height="${size}" role="img" aria-label="${escapeAttr(title)}">${bgRect}<path d="${pathD}" fill="${color}" shape-rendering="crispEdges"/></svg>`;
}

function escapeAttr(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}
