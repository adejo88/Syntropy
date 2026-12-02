/** Built-in NAS names written by bootstrap when dns-name is left at the default. */
export const STATIC_HOTSPOT_LOGIN_HOSTS = [
  "login.hotspot",
  "hotspot.local",
] as const;

/**
 * URL base for parsing relative MikroTik login targets. Not a login target:
 * routers use different hotspot subnets (10.10.0.1/24, 10.54.0.1/16,
 * 10.20.x.1/24), so posting here would hit another router's address.
 */
export const DEFAULT_HOTSPOT_LOGIN_URL = "http://10.10.0.1/login";

/** Router fields from GET /v1/portal/{slug}/packages that pick the login target. */
export type RouterLoginInfo = {
  hotspot_gateway_ip?: string | null;
  hotspot_login_base_url?: string | null;
  hotspot_dns_name?: string | null;
};

/** Hostname from a URL, host:port, or bare dns-name. */
export function normalizeLoginHost(raw: string): string {
  const trimmed = raw.trim().toLowerCase();
  if (!trimmed) return "";
  try {
    const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed)
      ? trimmed
      : `http://${trimmed}`;
    const host = new URL(withScheme).hostname.toLowerCase();
    return host.replace(/\.$/, "");
  } catch {
    return trimmed.replace(/\.$/, "");
  }
}

/**
 * True when `raw` is a MikroTik login form we may POST credentials to.
 * extraHosts are first-party names from the router (dns-name / login base URL).
 * `.wifi` is a public gTLD — never allow it as a wildcard.
 */
export function allowedHotspotLogin(
  raw: string,
  extraHosts: readonly string[] = [],
): boolean {
  const trimmed = raw.trim();
  if (!trimmed) return false;
  try {
    const u = new URL(trimmed, "http://10.10.0.1");
    if (u.protocol !== "http:" && u.protocol !== "https:") return false;
    const host = u.hostname.toLowerCase();
    if (
      (STATIC_HOTSPOT_LOGIN_HOSTS as readonly string[]).includes(host)
    ) {
      return true;
    }
    for (const extra of extraHosts) {
      const want = normalizeLoginHost(extra);
      if (want && want === host) return true;
    }
    const parts = host.split(".").map(Number);
    if (parts.length !== 4 || parts.some((n) => Number.isNaN(n))) return false;
    const [a, b] = parts;
    if (a === 10) return true;
    if (a === 192 && b === 168) return true;
    if (a === 172 && b >= 16 && b <= 31) return true;
    if (a === 127) return true;
    return false;
  } catch {
    return false;
  }
}

/**
 * This router's own DNS-free login URL: its hotspot gateway IP (device-verified
 * 2026-10-05: a dns-name form died on phones whose resolver could not answer
 * the fake .wifi TLD). Null when the API does not know the gateway, so the
 * caller uses the router's own link-login rather than another subnet.
 */
export function hotspotLoginFallback(
  info: RouterLoginInfo | null | undefined,
): string | null {
  const ip = (info?.hotspot_gateway_ip ?? "").trim();
  const parts = ip.split(".");
  if (
    parts.length !== 4 ||
    parts.some((p) => !/^\d{1,3}$/.test(p) || Number(p) > 255)
  ) {
    return null;
  }
  const url = `http://${ip}/login`;
  // RFC 1918 only: a public address is never a hotspot bridge.
  return allowedHotspotLogin(url) && !ip.startsWith("127.") ? url : null;
}

/** Router gateway IP first, then an allowed captive `link-login`, else null. */
export function resolveHotspotLogin(
  linkLogin: string | null | undefined,
  extraHosts: readonly string[] = [],
  fallback?: string | null,
): string | null {
  // The IP-form fallback wins when present: the auto-POST must not depend on
  // the client resolving the NAS dns-name (device-verified 2026-10-05).
  const fb = (fallback ?? "").trim();
  if (fb && allowedHotspotLogin(fb, extraHosts)) return fb;
  const raw = (linkLogin ?? "").trim();
  if (raw && allowedHotspotLogin(raw, extraHosts)) return raw;
  return null;
}

/**
 * Post-login destination policy: carry the client's own captive-probe URL
 * (captive.apple.com/hotspot-detect.html, generate_204, msftconnecttest) —
 * each OS auto-dismisses its captive window only when the login webview
 * itself loads the URL it probed. When the probe URL did not survive (dst
 * dropped or absent), send none: connect.html falls back to the NAS's own
 * $(link-orig), and alogin.html shows a static card. Never substitute an
 * external destination — the CNA would park on a site the OS cannot read as
 * a success signal and never close.
 */

/** Destination passed to the router as ?dst= (post-login landing page). */
export function safeDestination(dst: string | null | undefined): string {
  return decodeDestination(dst);
}

/**
 * Recover a voucher code from a carried destination URL. When a scanned
 * voucher QR hits a network whose walled garden misses the portal host, the
 * router delivers the originally requested URL — `?code=` and all — to Gate
 * inside dst/link-orig instead of as its own query param. Pull the code back
 * out so prefill still works; on a correct deployment the direct `?code=`
 * param wins and this never fires.
 */
export function codeFromCarriedUrl(raw: string | null | undefined): string {
  let s = (raw ?? "").trim();
  if (!s) return "";
  for (let i = 0; i < 3; i++) {
    try {
      const code = new URL(s).searchParams.get("code");
      return (code ?? "").trim();
    } catch {
      try {
        const next = decodeURIComponent(s);
        if (next === s) return "";
        s = next;
      } catch {
        return "";
      }
    }
  }
  return "";
}

/**
 * Undo MikroTik `$(link-orig-esc)` double-encoding.
 * Drops any destination pointing back into the portal itself or router servlets,
 * but PRESERVES the client's original captive probe target (e.g. generate_204, hotspot-detect.html)
 * so Android and Apple devices can receive their native success signals and auto-dismiss.
 */
export function decodeDestination(
  raw: string | null | undefined,
  portalOrigin?: string | null,
): string {
  let s = (raw ?? "").trim();
  if (!s) return "";
  for (let i = 0; i < 3; i++) {
    try {
      const u = new URL(s);
      if (u.protocol !== "http:" && u.protocol !== "https:") return "";
      const origin = (portalOrigin ?? "").trim();
      if (origin) {
        try {
          if (u.origin === new URL(origin).origin) {
            // Drop any destination pointing back into the portal itself
            return "";
          }
        } catch {
          /* ignore bad portal origin */
        }
      }
      if (isNasServletPath(u.pathname)) return "";
      return s;
    } catch {
      try {
        const next = decodeURIComponent(s);
        if (next === s) return "";
        s = next;
      } catch {
        return "";
      }
    }
  }
  return "";
}

function latin1Bytes(s: string): Uint8Array {
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i) & 0xff;
  return out;
}

function concatBytes(...parts: Uint8Array[]): Uint8Array {
  let n = 0;
  for (const p of parts) n += p.length;
  const out = new Uint8Array(n);
  let o = 0;
  for (const p of parts) {
    out.set(p, o);
    o += p.length;
  }
  return out;
}

/** RouterOS login.html: hexMD5(chap-id + password + chap-challenge). */
export function mikrotikChapPassword(
  chapId: string,
  password: string,
  challenge: string,
): string {
  return md5Hex(
    concatBytes(latin1Bytes(chapId), latin1Bytes(password), latin1Bytes(challenge)),
  );
}

function isNasServletPath(pathname: string): boolean {
  const p = pathname.replace(/\/+$/, "") || "/";
  return (
    p === "/login" ||
    p === "/status" ||
    p === "/logout" ||
    p === "/alogin" ||
    p.endsWith("/connect.html") ||
    p.endsWith("/login.html")
  );
}

/** After Access-Accept, land on the NAS status page when dst is missing or Gate. */
export function nasStatusURL(loginTarget: string): string {
  try {
    const u = new URL(loginTarget.split("?")[0], DEFAULT_HOTSPOT_LOGIN_URL);
    u.pathname = "/status";
    u.search = "";
    u.hash = "";
    return u.toString();
  } catch {
    return "http://login.hotspot/status";
  }
}

/**
 * Router-hosted connect page (same origin as /login). Gate navigates here
 * after voucher/payment so the PAP POST is not mixed-content.
 */
export function hotspotConnectURL(loginTarget: string): string {
  try {
    const u = new URL(loginTarget.split("?")[0], DEFAULT_HOTSPOT_LOGIN_URL);
    u.pathname = "/connect.html";
    u.search = "";
    u.hash = "";
    return u.toString();
  } catch {
    return "http://login.hotspot/connect.html";
  }
}

export type HotspotLoginInput = {
  target: string;
  username: string;
  password: string;
  dst?: string | null;
  chapId?: string | null;
  chapChallenge?: string | null;
  portalOrigin?: string | null;
  slug?: string | null;
};

export type HotspotLoginRequest = {
  action: string;
  fields: {
    username: string;
    password: string;
    dst?: string;
    "chap-id"?: string;
    "chap-challenge"?: string;
    popup?: string;
  };
};

/**
 * Fields posted to MikroTik /login by the router-hosted connect.html.
 * popup is omitted — CNA mini-browsers block the alogin window.open path
 * and bounce the user back to Gate.
 */
export function buildHotspotLogin(input: HotspotLoginInput): HotspotLoginRequest {
  const action = input.target.split("?")[0];
  // Empty dst is intentional: the NAS falls back to its own $(link-orig) —
  // see the destination-policy note above.
  const dst = decodeDestination(input.dst, input.portalOrigin);
  // Always PAP plaintext. CHAP-hashing the voucher/payment password while
  // login-by includes http-pap makes FreeRADIUS compare an MD5 hex to
  // Cleartext-Password → Access-Reject → login.html bounce to Gate.
  return {
    action,
    fields: {
      username: input.username,
      password: input.password,
      dst,
    },
  };
}

/** Top-level HTTP URL Gate uses to hand the phone to the NAS connect page. */
export function buildHotspotConnectHref(input: HotspotLoginInput): string {
  const req = buildHotspotLogin(input);
  const q = new URLSearchParams();
  q.set("username", req.fields.username);
  q.set("password", req.fields.password);
  if (req.fields.dst) q.set("dst", req.fields.dst);
  return `${hotspotConnectURL(req.action)}?${q.toString()}`;
}

/* Compact MD5 (RFC 1321). Browser SubtleCrypto has no MD5. */
function md5Hex(bytes: Uint8Array): string {
  const hex = "0123456789abcdef";
  const out = md5(bytes);
  let s = "";
  for (let i = 0; i < out.length; i++) {
    s += hex[(out[i] >> 4) & 0xf] + hex[out[i] & 0xf];
  }
  return s;
}

function md5(bytes: Uint8Array): Uint8Array {
  const orig = bytes.length;
  const bitLen = orig * 8;
  let len = orig + 1;
  while (len % 64 !== 56) len++;
  const buf = new Uint8Array(len + 8);
  buf.set(bytes);
  buf[orig] = 0x80;
  const view = new DataView(buf.buffer);
  view.setUint32(buf.length - 8, bitLen >>> 0, true);
  view.setUint32(buf.length - 4, Math.floor(bitLen / 0x100000000), true);

  let a = 0x67452301;
  let b = 0xefcdab89;
  let c = 0x98badcfe;
  let d = 0x10325476;

  const rot = (x: number, n: number) => (x << n) | (x >>> (32 - n));
  const add = (x: number, y: number) => (x + y) >>> 0;

  const cmn = (q: number, a0: number, b0: number, x: number, s: number, t: number) =>
    add(rot(add(add(a0, q), add(x, t)), s), b0);
  const ff = (a0: number, b0: number, c0: number, d0: number, x: number, s: number, t: number) =>
    cmn((b0 & c0) | (~b0 & d0), a0, b0, x, s, t);
  const gg = (a0: number, b0: number, c0: number, d0: number, x: number, s: number, t: number) =>
    cmn((b0 & d0) | (c0 & ~d0), a0, b0, x, s, t);
  const hh = (a0: number, b0: number, c0: number, d0: number, x: number, s: number, t: number) =>
    cmn(b0 ^ c0 ^ d0, a0, b0, x, s, t);
  const ii = (a0: number, b0: number, c0: number, d0: number, x: number, s: number, t: number) =>
    cmn(c0 ^ (b0 | ~d0), a0, b0, x, s, t);

  for (let i = 0; i < buf.length; i += 64) {
    const x = new Uint32Array(16);
    for (let j = 0; j < 16; j++) x[j] = view.getUint32(i + j * 4, true);
    const aa = a, bb = b, cc = c, dd = d;

    a = ff(a, b, c, d, x[0], 7, 0xd76aa478);
    d = ff(d, a, b, c, x[1], 12, 0xe8c7b756);
    c = ff(c, d, a, b, x[2], 17, 0x242070db);
    b = ff(b, c, d, a, x[3], 22, 0xc1bdceee);
    a = ff(a, b, c, d, x[4], 7, 0xf57c0faf);
    d = ff(d, a, b, c, x[5], 12, 0x4787c62a);
    c = ff(c, d, a, b, x[6], 17, 0xa8304613);
    b = ff(b, c, d, a, x[7], 22, 0xfd469501);
    a = ff(a, b, c, d, x[8], 7, 0x698098d8);
    d = ff(d, a, b, c, x[9], 12, 0x8b44f7af);
    c = ff(c, d, a, b, x[10], 17, 0xffff5bb1);
    b = ff(b, c, d, a, x[11], 22, 0x895cd7be);
    a = ff(a, b, c, d, x[12], 7, 0x6b901122);
    d = ff(d, a, b, c, x[13], 12, 0xfd987193);
    c = ff(c, d, a, b, x[14], 17, 0xa679438e);
    b = ff(b, c, d, a, x[15], 22, 0x49b40821);

    a = gg(a, b, c, d, x[1], 5, 0xf61e2562);
    d = gg(d, a, b, c, x[6], 9, 0xc040b340);
    c = gg(c, d, a, b, x[11], 14, 0x265e5a51);
    b = gg(b, c, d, a, x[0], 20, 0xe9b6c7aa);
    a = gg(a, b, c, d, x[5], 5, 0xd62f105d);
    d = gg(d, a, b, c, x[10], 9, 0x02441453);
    c = gg(c, d, a, b, x[15], 14, 0xd8a1e681);
    b = gg(b, c, d, a, x[4], 20, 0xe7d3fbc8);
    a = gg(a, b, c, d, x[9], 5, 0x21e1cde6);
    d = gg(d, a, b, c, x[14], 9, 0xc33707d6);
    c = gg(c, d, a, b, x[3], 14, 0xf4d50d87);
    b = gg(b, c, d, a, x[8], 20, 0x455a14ed);
    a = gg(a, b, c, d, x[13], 5, 0xa9e3e905);
    d = gg(d, a, b, c, x[2], 9, 0xfcefa3f8);
    c = gg(c, d, a, b, x[7], 14, 0x676f02d9);
    b = gg(b, c, d, a, x[12], 20, 0x8d2a4c8a);

    a = hh(a, b, c, d, x[5], 4, 0xfffa3942);
    d = hh(d, a, b, c, x[8], 11, 0x8771f681);
    c = hh(c, d, a, b, x[11], 16, 0x6d9d6122);
    b = hh(b, c, d, a, x[14], 23, 0xfde5380c);
    a = hh(a, b, c, d, x[1], 4, 0xa4beea44);
    d = hh(d, a, b, c, x[4], 11, 0x4bdecfa9);
    c = hh(c, d, a, b, x[7], 16, 0xf6bb4b60);
    b = hh(b, c, d, a, x[10], 23, 0xbebfbc70);
    a = hh(a, b, c, d, x[13], 4, 0x289b7ec6);
    d = hh(d, a, b, c, x[0], 11, 0xeaa127fa);
    c = hh(c, d, a, b, x[3], 16, 0xd4ef3085);
    b = hh(b, c, d, a, x[6], 23, 0x04881d05);
    a = hh(a, b, c, d, x[9], 4, 0xd9d4d039);
    d = hh(d, a, b, c, x[12], 11, 0xe6db99e5);
    c = hh(c, d, a, b, x[15], 16, 0x1fa27cf8);
    b = hh(b, c, d, a, x[2], 23, 0xc4ac5665);

    a = ii(a, b, c, d, x[0], 6, 0xf4292244);
    d = ii(d, a, b, c, x[7], 10, 0x432aff97);
    c = ii(c, d, a, b, x[14], 15, 0xab9423a7);
    b = ii(b, c, d, a, x[5], 21, 0xfc93a039);
    a = ii(a, b, c, d, x[12], 6, 0x655b59c3);
    d = ii(d, a, b, c, x[3], 10, 0x8f0ccc92);
    c = ii(c, d, a, b, x[10], 15, 0xffeff47d);
    b = ii(b, c, d, a, x[1], 21, 0x85845dd1);
    a = ii(a, b, c, d, x[8], 6, 0x6fa87e4f);
    d = ii(d, a, b, c, x[15], 10, 0xfe2ce6e0);
    c = ii(c, d, a, b, x[6], 15, 0xa3014314);
    b = ii(b, c, d, a, x[13], 21, 0x4e0811a1);
    a = ii(a, b, c, d, x[4], 6, 0xf7537e82);
    d = ii(d, a, b, c, x[11], 10, 0xbd3af235);
    c = ii(c, d, a, b, x[2], 15, 0x2ad7d2bb);
    b = ii(b, c, d, a, x[9], 21, 0xeb86d391);

    a = add(a, aa);
    b = add(b, bb);
    c = add(c, cc);
    d = add(d, dd);
  }

  const out = new Uint8Array(16);
  const ov = new DataView(out.buffer);
  ov.setUint32(0, a, true);
  ov.setUint32(4, b, true);
  ov.setUint32(8, c, true);
  ov.setUint32(12, d, true);
  return out;
}
