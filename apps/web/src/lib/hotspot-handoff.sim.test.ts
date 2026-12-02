/**
 * Simulation of the portal -> router handoff ("second step").
 *
 * A fake RouterOS hotspot serves the REAL generated html-directory pages
 * (golden copies of fleet.HotspotHTML, kept in sync by Go's
 * TestHotspotHTMLGolden), expands `$(variable)` the way the servlet does, and
 * implements POST /login per RouterOS semantics (http-pap plain password,
 * http-chap md5(chap-id + password + chap-challenge), login-by gating, MAC
 * cookie). The "browser" runs the page's own <script> in a vm with a minimal
 * DOM, then performs the form submission it recorded. Nothing here talks to a
 * real router: the server binds to 127.0.0.1 on an ephemeral port.
 *
 * What it cannot prove (needs a real router): that RouterOS serves
 * connect.html to an unauthenticated client, that mac-cookies are dropped on
 * Disconnect, and phone-OS captive-window behaviour. See the lab checklist.
 */
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import http from "node:http";
import { test } from "node:test";
import vm from "node:vm";
import {
  buildHotspotConnectHref,
  mikrotikChapPassword,
  resolveHotspotLogin,
} from "./hotspot-login.ts";

const GOLDEN = new URL(
  "../../../../services/api/internal/fleet/testdata/golden/",
  import.meta.url,
);
const page = (name: string) =>
  readFileSync(new URL(`hotspot/${name}`, GOLDEN), "utf8");

type Ctx = { mac: string; userAgentMac: string };
type RouterOpts = {
  /** profile dns-name; "" = none, so $(hostname) is the IP. */
  dnsName?: string;
  loginBy?: string[];
  users?: Record<string, string>;
  /** original URL the client first asked for ($(link-orig)). */
  linkOrig?: string;
  /** Extra RADIUS-side refusal (e.g. Simultaneous-Use). */
  authorize?: (username: string, ctx: Ctx) => string | null;
  /** phones whose resolver cannot answer the router's dns-name */
  dnsBroken?: boolean;
};

type Router = {
  port: number;
  origin: string;
  posts: { fields: Record<string, string>; contentType: string; path: string }[];
  active: Map<string, string>; // mac -> username
  cookies: Map<string, { u: string; p: string }>;
  disconnect(mac: string, dropCookie: boolean): void;
  close(): Promise<void>;
  opts: Required<Pick<RouterOpts, "dnsName" | "loginBy" | "users" | "linkOrig">> &
    RouterOpts;
};

function expand(tpl: string, vars: Record<string, string>): string {
  let out = tpl;
  // $(if name == "x") … $(endif)   and   $(if name) … $(endif)
  out = out.replace(
    /\$\(if ([\w-]+)(?: == "([^"]*)")?\)([\s\S]*?)\$\(endif\)/g,
    (_m, name: string, eq: string | undefined, body: string) => {
      const v = vars[name] ?? "";
      const ok = eq === undefined ? v !== "" : v === eq;
      return ok ? body : "";
    },
  );
  return out.replace(/\$\(([\w-]+)\)/g, (_m, name: string) => vars[name] ?? "");
}

const esc = (s: string) => encodeURIComponent(s);

async function startRouter(o: RouterOpts = {}): Promise<Router> {
  const opts = {
    dnsName: "",
    loginBy: ["http-pap", "cookie", "mac-cookie"],
    users: { u1: "pw1" } as Record<string, string>,
    linkOrig: "http://captive.apple.com/hotspot-detect.html",
    ...o,
  };
  const posts: Router["posts"] = [];
  const active = new Map<string, string>();
  const cookies = new Map<string, { u: string; p: string }>();
  let port = 0;

  const hostname = () => opts.dnsName || `127.0.0.1:${port}`;
  const baseVars = (extra: Record<string, string> = {}) => {
    const h = hostname();
    return {
      hostname: h,
      identity: "syn-test",
      "server-name": "hs-syntropy",
      "server-address": `127.0.0.1:${port}`,
      "link-login": `http://${h}/login?dst=${opts.linkOrig}`,
      "link-login-only": `http://${h}/login`,
      "link-orig": opts.linkOrig,
      "link-orig-esc": esc(opts.linkOrig),
      "link-status": `http://${h}/status`,
      "plain-passwd": opts.loginBy.includes("http-pap") ? "yes" : "no",
      ...extra,
    };
  };

  function tryLogin(
    username: string,
    password: string,
    chap: { id: string; challenge: string } | null,
    ctx: Ctx,
  ): string | null {
    const stored = opts.users[username];
    if (stored === undefined) return "invalid username or password";
    if (chap) {
      if (!opts.loginBy.includes("http-chap")) return "chap login not allowed";
      const want = createHash("md5")
        .update(Buffer.from(chap.id + stored + chap.challenge, "latin1"))
        .digest("hex");
      if (password !== want) return "invalid username or password";
    } else {
      if (!opts.loginBy.includes("http-pap")) {
        return "web browser did not send challenge response (try again, enable JavaScript)";
      }
      if (password !== stored) return "invalid username or password";
    }
    return opts.authorize?.(username, ctx) ?? null;
  }

  const server = http.createServer((req, res) => {
    const url = new URL(req.url ?? "/", `http://127.0.0.1:${port}`);
    const mac = String(req.headers["x-sim-mac"] ?? "AA:BB:CC:00:00:01");
    const ctx: Ctx = { mac, userAgentMac: mac };
    const send = (html: string) => {
      res.writeHead(200, { "content-type": "text/html" });
      res.end(html);
    };
    const accept = (username: string, dst: string) => {
      active.set(mac, username);
      if (opts.loginBy.includes("mac-cookie") && opts.users[username] !== undefined) {
        cookies.set(mac, { u: username, p: opts.users[username] });
      }
      send(
        expand(page("alogin.html"), baseVars({ "link-redirect": dst || opts.linkOrig })),
      );
    };

    // MAC cookie: an unauthenticated known device is logged in by the router
    // without any form post.
    if (req.method === "GET" && !active.has(mac) && cookies.has(mac)) {
      const c = cookies.get(mac)!;
      if (tryLogin(c.u, c.p, null, ctx) === null) return accept(c.u, "");
    }

    if (req.method === "POST" && url.pathname === "/login") {
      let body = "";
      req.on("data", (d) => (body += d));
      req.on("end", () => {
        const fields = Object.fromEntries(new URLSearchParams(body));
        posts.push({
          fields,
          contentType: String(req.headers["content-type"] ?? ""),
          path: url.pathname,
        });
        const chap =
          fields["chap-id"] !== undefined
            ? { id: fields["chap-id"], challenge: fields["chap-challenge"] ?? "" }
            : null;
        const err = tryLogin(fields.username ?? "", fields.password ?? "", chap, ctx);
        if (err) {
          return send(expand(page("error.html"), baseVars({ error: err })));
        }
        accept(fields.username, fields.dst ?? "");
      });
      return;
    }
    const file = url.pathname === "/login" ? "login.html" : url.pathname.slice(1);
    if (["login.html", "connect.html", "alogin.html", "error.html"].includes(file)) {
      return send(expand(page(file), baseVars({ username: url.searchParams.get("username") ?? "" })));
    }
    res.writeHead(404);
    res.end();
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  port = (server.address() as { port: number }).port;
  return {
    port,
    origin: `http://127.0.0.1:${port}`,
    posts,
    active,
    cookies,
    disconnect(mac, dropCookie) {
      active.delete(mac);
      if (dropCookie) cookies.delete(mac);
    },
    close: () => new Promise<void>((r) => server.close(() => r())),
    opts,
  };
}

/** Minimal phone browser: resolver, top-level navigation, page scripts. */
class Phone {
  router: Router;
  mac: string;
  constructor(router: Router, mac = "AA:BB:CC:00:00:01") {
    this.router = router;
    this.mac = mac;
  }
  private target(u: URL): string {
    const r = this.router;
    if (u.hostname === "127.0.0.1" && Number(u.port) === r.port) return r.origin;
    if (r.opts.dnsName && u.hostname === r.opts.dnsName) {
      if (r.opts.dnsBroken) throw new Error(`ERR_NAME_NOT_RESOLVED ${u.hostname}`);
      return r.origin;
    }
    throw new Error(`ERR_CONNECTION_TIMED_OUT ${u.host} (not this router)`);
  }
  async get(href: string): Promise<{ url: URL; html: string }> {
    const u = new URL(href);
    const res = await fetch(this.target(u) + u.pathname + u.search, {
      headers: { "x-sim-mac": this.mac },
    });
    return { url: u, html: await res.text() };
  }
  async post(action: URL, fields: Record<string, string>) {
    const res = await fetch(this.target(action) + action.pathname + action.search, {
      method: "POST",
      headers: {
        "x-sim-mac": this.mac,
        "content-type": "application/x-www-form-urlencoded",
      },
      body: new URLSearchParams(fields).toString(),
    });
    return { url: action, html: await res.text() };
  }

  /** Run the page's scripts + onload; return the form it submitted, if any. */
  runPage(html: string, url: URL) {
    const inputs: Record<string, { value: string }> = {};
    const formTag = /<form name="login"([^>]*)>([\s\S]*?)<\/form>/.exec(html);
    const attrs = new Map<string, string>();
    let submitted: { action: URL; method: string; fields: Record<string, string> } | null = null;
    const texts: Record<string, { textContent: string; className: string }> = {};
    if (formTag) {
      for (const m of formTag[1].matchAll(/(\w+)="([^"]*)"/g)) attrs.set(m[1], m[2]);
      for (const m of formTag[2].matchAll(/<input type="hidden" name="([^"]+)" value="([^"]*)"/g)) {
        inputs[m[1]] = { value: m[2] };
      }
    }
    const form = {
      ...inputs,
      getAttribute: (n: string) => attrs.get(n) ?? null,
      setAttribute: (n: string, v: string) => void attrs.set(n, v),
      submit: () => {
        submitted = {
          action: new URL(attrs.get("action") ?? "", url),
          method: (attrs.get("method") ?? "get").toLowerCase(),
          fields: Object.fromEntries(Object.entries(inputs).map(([k, v]) => [k, v.value])),
        };
      },
    };
    const document = {
      forms: { login: form },
      location: { search: url.search, href: url.href },
      getElementById: (id: string) => (texts[id] ??= { textContent: "", className: "" }),
    };
    const ctx = vm.createContext({ document, URL, RegExp, decodeURIComponent, setTimeout: () => 0 });
    for (const m of html.matchAll(/<script>([\s\S]*?)<\/script>/g)) vm.runInContext(m[1], ctx);
    const onload = /<body onload="([^"]+)"/.exec(html)?.[1];
    if (onload) vm.runInContext(onload, ctx);
    return { submitted: submitted as typeof submitted, texts };
  }

  /** Full handoff: open the portal-built href, run connect.html, post /login. */
  async handoff(href: string) {
    const first = await this.get(href);
    const run = this.runPage(first.html, first.url);
    if (!run.submitted) return { page: first, run, result: null as null | { url: URL; html: string } };
    const result = await this.post(run.submitted.action, run.submitted.fields);
    return { page: first, run, result };
  }
}

function portalHref(router: Router, user: string, pass: string, dst?: string, fallback?: string | null, linkLogin?: string) {
  const target = resolveHotspotLogin(linkLogin ?? null, [], fallback === undefined ? `${router.origin}/login` : fallback);
  assert.ok(target, "portal must resolve a login target");
  return buildHotspotConnectHref({ target, username: user, password: pass, dst, portalOrigin: "https://gate.example" });
}

const connected = (html: string) => /You are connected/.test(html);
const redirectOf = (html: string) => /var raw = \("([^"]*)"\)/.exec(html)?.[1] ?? null;

// ---------------------------------------------------------------------------

test("first redeem, resume and takeover all hand the router the same PAP form", async () => {
  const router = await startRouter({ users: { e_aaaa: "S3cretPw" } });
  try {
    // Each path (fresh redeem, same-phone resume, takeover by a new phone)
    // reaches the portal as the same {username, password} from the API.
    for (const mac of ["AA:BB:CC:00:00:01", "AA:BB:CC:00:00:01", "AA:BB:CC:00:00:02"]) {
      router.disconnect(mac, true);
      const phone = new Phone(router, mac);
      const out = await phone.handoff(portalHref(router, "e_aaaa", "S3cretPw"));
      assert.ok(out.result, "connect.html must auto-submit");
      assert.equal(out.run.submitted!.method, "post");
      assert.equal(out.run.submitted!.action.origin, router.origin, "POST must be same-origin to the page");
      assert.equal(out.run.submitted!.action.pathname, "/login");
      assert.ok(connected(out.result!.html), `login rejected: ${out.result!.html.slice(0, 200)}`);
    }
    const last = router.posts.at(-1)!;
    assert.deepEqual(Object.keys(last.fields).sort(), ["dst", "password", "username"]);
    assert.equal(last.fields.password, "S3cretPw", "PAP: plain password, not an md5 digest");
    assert.match(last.contentType, /application\/x-www-form-urlencoded/);
    assert.equal(router.posts.length, 3);
  } finally {
    await router.close();
  }
});

test("the form posts to this router's own origin even when the profile has a dns-name", async () => {
  // Profile dns-name=login.hotspot makes $(link-login-only) http://login.hotspot/login.
  // A phone whose resolver cannot answer that name (strict Private DNS, fake
  // TLD — device-verified 2026-10-05) must still log in through the gateway IP.
  const router = await startRouter({ dnsName: "login.hotspot", dnsBroken: true, users: { u1: "pw1" } });
  try {
    const phone = new Phone(router);
    const out = await phone.handoff(portalHref(router, "u1", "pw1"));
    assert.ok(out.result, "connect.html loaded by gateway IP");
    assert.equal(out.run.submitted!.action.origin, router.origin, `form action ${out.run.submitted!.action.href} is not the page's origin`);
    assert.ok(connected(out.result!.html));
  } finally {
    await router.close();
  }
});

test("passwords with reserved characters survive query string -> form -> PAP", async () => {
  const pw = `p&ss+w%rd "q"=1 é#`;
  const router = await startRouter({ users: { "e_x y": pw } });
  try {
    const out = await new Phone(router).handoff(portalHref(router, "e_x y", pw));
    assert.equal(router.posts[0].fields.password, pw);
    assert.equal(router.posts[0].fields.username, "e_x y");
    assert.ok(connected(out.result!.html));
  } finally {
    await router.close();
  }
});

test("post-login destination: captive probe is preserved, Gate and servlet paths fall back to link-orig", async () => {
  const router = await startRouter();
  try {
    const probe = "http://connectivitycheck.gstatic.com/generate_204";
    let out = await new Phone(router).handoff(portalHref(router, "u1", "pw1", probe));
    assert.equal(router.posts.at(-1)!.fields.dst, probe);
    assert.equal(redirectOf(out.result!.html), probe);

    router.disconnect("AA:BB:CC:00:00:01", true);
    out = await new Phone(router).handoff(portalHref(router, "u1", "pw1", "https://gate.example/p/shop?x=1"));
    assert.equal(router.posts.at(-1)!.fields.dst, router.opts.linkOrig, "Gate URL must never be the landing page");
    assert.equal(redirectOf(out.result!.html), router.opts.linkOrig);

    router.disconnect("AA:BB:CC:00:00:01", true);
    out = await new Phone(router).handoff(portalHref(router, "u1", "pw1", "http://10.10.0.1/login"));
    assert.equal(router.posts.at(-1)!.fields.dst, router.opts.linkOrig);
  } finally {
    await router.close();
  }
});

test("wrong or revoked credentials land on the router error page, not a loop to Gate", async () => {
  const router = await startRouter({ users: { u1: "pw1" } });
  try {
    const out = await new Phone(router).handoff(portalHref(router, "u1", "WRONG"));
    assert.ok(out.result);
    assert.match(out.result!.html, /invalid username or password/);
    assert.doesNotMatch(out.result!.html, /http-equiv="refresh"/i);
    assert.ok(!connected(out.result!.html));
  } finally {
    await router.close();
  }
});

test("takeover: a second phone is refused while the first holds the session, then admitted", async () => {
  // RADIUS Simultaneous-Use=1, as FreeRADIUS enforces it from radacct.
  const router = await startRouter({
    users: { e_t: "pw" },
    authorize: (_u, ctx) =>
      [...router.active.entries()].some(([m]) => m !== ctx.mac)
        ? "simultaneous session limit reached"
        : null,
  });
  try {
    const oldPhone = new Phone(router, "AA:BB:CC:00:00:0A");
    const newPhone = new Phone(router, "AA:BB:CC:00:00:0B");
    assert.ok(connected((await oldPhone.handoff(portalHref(router, "e_t", "pw"))).result!.html));

    let out = await newPhone.handoff(portalHref(router, "e_t", "pw"));
    assert.match(out.result!.html, /simultaneous/, "without the kick the new phone is refused");

    // The API's takeover kick = CoA Disconnect of the old session (cookie
    // removal assumed — see lab checklist).
    router.disconnect("AA:BB:CC:00:00:0A", true);
    out = await newPhone.handoff(portalHref(router, "e_t", "pw"));
    assert.ok(connected(out.result!.html), "after the kick the new phone logs in with the same credentials");
  } finally {
    await router.close();
  }
});

test("mac-cookie: a returning phone is logged in by the router; a disconnected one needs the portal again", async () => {
  const router = await startRouter({ users: { u1: "pw1" } });
  try {
    const phone = new Phone(router);
    await phone.handoff(portalHref(router, "u1", "pw1"));
    assert.equal(router.posts.length, 1);
    // Session ends without logout (idle/out of range): router re-logs the MAC in.
    router.disconnect(phone.mac, false);
    const back = await phone.get(`${router.origin}/login`);
    assert.ok(connected(back.html), "mac-cookie login needs no form post");
    assert.equal(router.posts.length, 1);
    // Disconnect/logout removes the cookie: the portal handoff is needed again.
    router.disconnect(phone.mac, true);
    const again = await phone.get(`${router.origin}/login`);
    assert.ok(!connected(again.html));
  } finally {
    await router.close();
  }
});

test("login-by without http-pap rejects the portal's plain password (why the profile pins http-pap)", async () => {
  const router = await startRouter({ loginBy: ["http-chap", "cookie"] });
  try {
    const out = await new Phone(router).handoff(portalHref(router, "u1", "pw1"));
    assert.match(out.result!.html, /did not send challenge response/);
  } finally {
    await router.close();
  }
});

test("CHAP digest helper equals the router's md5(chap-id + password + chap-challenge)", () => {
  const id = "\x1a", ch = "\x01\x02abcXYZ\xfe";
  const want = createHash("md5").update(Buffer.from(id + "pw" + ch, "latin1")).digest("hex");
  assert.equal(mikrotikChapPassword(id, "pw", ch), want);
});

test("no gateway IP: falls back to the router's own link-login; neither known means no auto-connect", async () => {
  const router = await startRouter({ dnsName: "login.hotspot", users: { u1: "pw1" } });
  try {
    const target = resolveHotspotLogin("http://login.hotspot/login", [], null);
    assert.equal(target, "http://login.hotspot/login");
    const href = buildHotspotConnectHref({ target: target!, username: "u1", password: "pw1" });
    assert.match(href, /^http:\/\/login\.hotspot\/connect\.html\?/);
    // Works only where the phone can resolve the router's dns-name.
    const ok = await new Phone(router).handoff(href);
    assert.ok(connected(ok.result!.html));
    // Resolver cannot answer: the navigation itself fails (a real risk the
    // gateway IP exists to remove).
    const broken = await startRouter({ dnsName: "login.hotspot", dnsBroken: true });
    try {
      await assert.rejects(new Phone(broken).handoff(href), /ERR_NAME_NOT_RESOLVED/);
    } finally {
      await broken.close();
    }
    assert.equal(resolveHotspotLogin(null, [], null), null);
    assert.equal(resolveHotspotLogin("http://203.0.113.5/login", [], null), null, "public login hosts are refused");
  } finally {
    await router.close();
  }
});

test("a gateway IP of another router is a dead end, never a silent success", async () => {
  const router = await startRouter();
  try {
    await assert.rejects(
      new Phone(router).handoff(portalHref(router, "u1", "pw1", undefined, "http://10.54.0.1/login")),
      /ERR_CONNECTION_TIMED_OUT/,
    );
  } finally {
    await router.close();
  }
});
