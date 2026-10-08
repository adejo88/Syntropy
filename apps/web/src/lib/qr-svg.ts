/**
 * Zero-dependency, lightweight QR Code SVG generator.
 *
 * Implements ISO/IEC 18004 QR Code standard for Byte Mode encoding across
 * Versions 1 to 6 with Error Correction Level L (~7%) and M (~15%).
 * Mask patterns 0-7 are evaluated with the standard penalty score and the
 * lowest-penalty mask is used, with matching format information — a fixed
 * mask is legal, but the penalty choice is what keeps small thermal-roll
 * symbols inside scanner decode margins.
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
  /** Quiet zone in modules. ISO/IEC 18004 requires 4 — going below it is why
   * printed symbols stop scanning on glossy stock. Default: 4 */
  quietZone?: number;
  /** Module fill color. Default: "#000000" */
  color?: string;
  /** Background fill color. Pass "transparent" for no background. Default: "#ffffff" */
  bgColor?: string;
  /** Accessibility title for SVG. Default: "QR Code" */
  title?: string;
};

/** Decoded symbol form handed to tests so they can rasterize + decode it. */
export type QrMatrix = {
  /** Module matrix, row-major. true = dark. Side length is version*4 + 17. */
  modules: boolean[][];
  /** Quiet zone (light modules) rendered on every side. */
  quietZone: number;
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

// Generator polynomial ∏(x + α^i), i = 0..degree-1, coefficients MSB-first.
// It must stay monic — scaling it by ∏α^i (as an earlier revision did) skews
// every remainder and makes the error-correction codewords undecodable.
function rsGeneratorPoly(degree: number): Uint8Array {
  let poly: number[] = [1];
  for (let i = 0; i < degree; i++) {
    const next = new Array<number>(poly.length + 1).fill(0);
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j]; // multiply by x
      next[j + 1] ^= gfMul(poly[j], GF_EXP[i]); // multiply by α^i
    }
    poly = next;
  }
  return new Uint8Array(poly);
}

function rsComputeEcc(data: Uint8Array, numEcc: number): Uint8Array {
  const gen = rsGeneratorPoly(numEcc);
  const res = new Uint8Array(numEcc);
  for (const byte of data) {
    const factor = byte ^ res[0];
    res.copyWithin(0, 1);
    res[numEcc - 1] = 0;
    for (let j = 0; j < numEcc; j++) {
      res[j] ^= gfMul(gen[j + 1], factor);
    }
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
    // Single group of two blocks (24 EC each): the 2x(67,43)+2x(68,44) shape
    // is V5-H, not M — carrying it here made every 63-84 byte payload land on
    // an interleaved symbol no scanner can decode.
    ecM: { ecCodewords: 48, blocks: [[2, 67, 43]] },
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

// Format information: 2-bit ECC indicator + 3-bit mask, protected by
// BCH(15,5) with generator 10100110111, then XORed with 0x5412. Scanners
// refuse the symbol outright when these bits disagree with the codewords,
// so they must be derived from the same ECC level the data was encoded with.
const ECC_FORMAT_BITS: Record<QrEcc, number> = { L: 0b01, M: 0b00 };

function formatInfoBits(ecc: QrEcc, mask: number): number {
  const data = (ECC_FORMAT_BITS[ecc] << 3) | mask;
  let rem = data << 10;
  for (let i = 14; i >= 10; i--) {
    if ((rem >> i) & 1) rem ^= 0x537 << (i - 10);
  }
  return ((data << 10) | rem) ^ 0x5412;
}

// The eight ISO/IEC 18004 data masks, evaluated over non-function modules.
const MASKS: ((row: number, col: number) => boolean)[] = [
  (r, c) => (r + c) % 2 === 0,
  (r) => r % 2 === 0,
  (_r, c) => c % 3 === 0,
  (r, c) => (r + c) % 3 === 0,
  (r, c) => (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0,
  (r, c) => ((r * c) % 2) + ((r * c) % 3) === 0,
  (r, c) => (((r * c) % 2) + ((r * c) % 3)) % 2 === 0,
  (r, c) => (((r + c) % 2) + ((r * c) % 3)) % 2 === 0,
];

// Penalty score per ISO/IEC 18004 §8.8.2: N1 runs, N2 same-color 2x2 blocks,
// N3 finder-like patterns, N4 dark/light balance. The lowest score wins.
function penaltyScore(modules: boolean[][]): number {
  const size = modules.length;
  let score = 0;

  // N1: runs of 5+ identical modules in every row and column.
  const linePenalty = (get: (i: number) => boolean) => {
    let run = 1;
    for (let i = 1; i < size; i++) {
      if (get(i) === get(i - 1)) {
        run++;
        if (run === 5) score += 3;
        else if (run > 5) score += 1;
      } else {
        run = 1;
      }
    }
  };
  for (let r = 0; r < size; r++) {
    linePenalty((c) => modules[r][c]);
  }
  for (let c = 0; c < size; c++) {
    linePenalty((r) => modules[r][c]);
  }

  // N2: every 2x2 block of a single color.
  for (let r = 0; r < size - 1; r++) {
    for (let c = 0; c < size - 1; c++) {
      const v = modules[r][c];
      if (
        modules[r][c + 1] === v &&
        modules[r + 1][c] === v &&
        modules[r + 1][c + 1] === v
      ) {
        score += 3;
      }
    }
  }

  // N3: 1011101 with four light modules on either side, in rows and columns.
  const likeFinder: number[][] = [
    [0, 0, 0, 0, 1, 0, 1, 1, 1, 0, 1],
    [1, 0, 1, 1, 1, 0, 1, 0, 0, 0, 0],
  ];
  const windowHit = (get: (i: number) => boolean, start: number, pat: number[]) => {
    for (let k = 0; k < pat.length; k++) {
      if ((get(start + k) ? 1 : 0) !== pat[k]) return false;
    }
    return true;
  };
  for (const pat of likeFinder) {
    for (let r = 0; r < size; r++) {
      for (let c = 0; c <= size - 11; c++) {
        if (windowHit((i) => modules[r][i], c, pat)) score += 40;
        if (windowHit((i) => modules[i][r], c, pat)) score += 40;
      }
    }
  }

  // N4: distance of the dark-module share from 50%.
  let dark = 0;
  for (const row of modules) {
    for (const v of row) if (v) dark++;
  }
  const total = size * size;
  score += Math.floor((Math.abs((dark * 100) / total - 50) / 5)) * 10;

  return score;
}

// Matrix construction and function patterns
function buildFunctionPatterns(
  vInfo: VersionInfo,
): { matrix: boolean[][]; isFunction: boolean[][] } {
  const size = vInfo.version * 4 + 17;
  const matrix: boolean[][] = Array.from({ length: size }, () =>
    Array(size).fill(false),
  );
  const isFunction: boolean[][] = Array.from({ length: size }, () =>
    Array(size).fill(false),
  );

  const setModule = (r: number, c: number, val: boolean) => {
    matrix[r][c] = val;
    isFunction[r][c] = true;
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
        if (isFunction[r][c]) continue; // Skip if overlapping finder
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
    if (!isFunction[6][i]) setModule(6, i, i % 2 === 0);
    if (!isFunction[i][6]) setModule(i, 6, i % 2 === 0);
  }

  // 4. Dark module
  setModule(4 * vInfo.version + 9, 8, true);

  // 5. Reserve format information areas
  for (let i = 0; i < 9; i++) {
    isFunction[8][i] = true;
    isFunction[i][8] = true;
  }
  for (let i = 0; i < 8; i++) {
    isFunction[8][size - 1 - i] = true;
    isFunction[size - 1 - i][8] = true;
  }

  return { matrix, isFunction };
}

// Data module placement in zig-zag 2-column steps, returning the raw
// (unmasked) data bits with their coordinates for the mask evaluation.
function placeData(
  vInfo: VersionInfo,
  isFunction: boolean[][],
  codewords: Uint8Array,
): { row: number; col: number; bit: boolean }[] {
  const size = vInfo.version * 4 + 17;
  const cells: { row: number; col: number; bit: boolean }[] = [];
  const totalBits = codewords.length * 8;
  const getBit = (idx: number) => {
    if (idx >= totalBits) return false;
    const b = codewords[idx >> 3];
    return ((b >> (7 - (idx & 7))) & 1) === 1;
  };

  let bitIdx = 0;
  let up = true;
  for (let right = size - 1; right > 0; right -= 2) {
    if (right === 6) right--; // Skip vertical timing column
    const rows = up
      ? Array.from({ length: size }, (_, i) => size - 1 - i)
      : Array.from({ length: size }, (_, i) => i);

    for (const r of rows) {
      for (const c of [right, right - 1]) {
        if (!isFunction[r][c]) {
          cells.push({ row: r, col: c, bit: getBit(bitIdx++) });
        }
      }
    }
    up = !up;
  }
  return cells;
}

function writeFormatBits(
  vInfo: VersionInfo,
  matrix: boolean[][],
  bits: number,
): void {
  const size = vInfo.version * 4 + 17;
  // ISO/IEC 18004 places format bit 0 (the LSB of the BCH codeword) at (0,8)
  // and bit 14 at (8,0). Writing them MSB-first here — as this generator used
  // to — reverses every format string, and scanners reject the symbol at the
  // format check before ever reading data.
  for (let i = 0; i < 15; i++) {
    const bit = ((bits >> i) & 1) === 1;
    // Top-left copy
    if (i <= 5) matrix[i][8] = bit;
    else if (i === 6) matrix[7][8] = bit;
    else if (i === 7) matrix[8][8] = bit;
    else if (i === 8) matrix[8][7] = bit;
    else matrix[8][14 - i] = bit;

    // Second copy split around the other finders
    if (i < 8) matrix[8][size - 1 - i] = bit;
    else matrix[size - 15 + i][8] = bit;
  }
}

function assembleMatrix(
  vInfo: VersionInfo,
  ecc: QrEcc,
  skeleton: { matrix: boolean[][]; isFunction: boolean[][] },
  cells: { row: number; col: number; bit: boolean }[],
  mask: number,
): boolean[][] {
  const out = skeleton.matrix.map((row) => row.slice());
  const maskFn = MASKS[mask];
  for (const cell of cells) {
    out[cell.row][cell.col] = cell.bit !== maskFn(cell.row, cell.col);
  }
  writeFormatBits(vInfo, out, formatInfoBits(ecc, mask));
  return out;
}

/**
 * Encode `text` into the raw module matrix. Exported so tests (and any future
 * raster consumer) can decode the symbol back instead of asserting on SVG text.
 */
export function buildQrMatrix(
  text: string,
  options?: Pick<QrSvgOptions, "ecc" | "quietZone">,
): QrMatrix {
  const ecc: QrEcc = options?.ecc || "M";
  const quietZone = options?.quietZone ?? 4;

  const vInfo = chooseVersion(new TextEncoder().encode(text).length, ecc);
  const codewords = encodePayload(text, vInfo, ecc);
  const skeleton = buildFunctionPatterns(vInfo);
  const cells = placeData(vInfo, skeleton.isFunction, codewords);

  let bestMask = 0;
  let bestScore = Infinity;
  let bestMatrix: boolean[][] | null = null;
  for (let mask = 0; mask < MASKS.length; mask++) {
    const candidate = assembleMatrix(vInfo, ecc, skeleton, cells, mask);
    const score = penaltyScore(candidate);
    if (score < bestScore) {
      bestScore = score;
      bestMask = mask;
      bestMatrix = candidate;
    }
  }

  return { modules: bestMatrix ?? assembleMatrix(vInfo, ecc, skeleton, cells, bestMask), quietZone };
}

/**
 * Generate a complete, standalone SVG string for the given text payload.
 */
export function generateQrSvg(
  text: string,
  options?: QrSvgOptions,
): string {
  const size = options?.size ?? 120;
  const color = options?.color || "#000000";
  const bgColor = options?.bgColor || "#ffffff";
  const title = options?.title || "QR Code";

  const { modules, quietZone } = buildQrMatrix(text, options);
  const matrixSize = modules.length;
  const fullSize = matrixSize + quietZone * 2;

  // Build combined SVG path
  let pathD = "";
  for (let r = 0; r < matrixSize; r++) {
    for (let c = 0; c < matrixSize; c++) {
      if (modules[r][c]) {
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
