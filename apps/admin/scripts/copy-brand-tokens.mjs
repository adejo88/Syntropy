import { copyFileSync, existsSync, mkdirSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const dest = resolve(here, "../src/brand-tokens.css");
// scripts/ sits one level under apps/admin, so the brand kit is three levels up.
const candidates = [
  process.env.SYNTROPY_BRAND_TOKENS,
  resolve(here, "../../../Syntropy-Blue-Brand/Web/brand-tokens.css"),
].filter((value) => typeof value === "string" && value.length > 0);

mkdirSync(dirname(dest), { recursive: true });
const source = candidates.find((path) => existsSync(path));
if (source) {
  copyFileSync(source, dest);
} else {
  writeFileSync(
    dest,
    "/* Syntropy-Blue-Brand/Web/brand-tokens.css was not in this build. No palette is invented here. */\n",
  );
}
