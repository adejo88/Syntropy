const uuid = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";

export type Route =
  | { name: "setup" }
  | { name: "home" }
  | { name: "orgs" }
  | { name: "fleet" }
  | { name: "router"; id: string }
  | { name: "users" }
  | { name: "audit" }
  | { name: "health" }
  | { name: "plans" }
  | { name: "codes" }
  | { name: "admins" }
  | { name: "org"; id: string }
  | { name: "subscription"; id: string }
  | { name: "unknown" };

const fixed: Record<string, Route> = {
  "/setup": { name: "setup" },
  "/": { name: "home" },
  "": { name: "home" },
  "/orgs": { name: "orgs" },
  "/fleet": { name: "fleet" },
  "/users": { name: "users" },
  "/audit": { name: "audit" },
  "/health": { name: "health" },
  "/plans": { name: "plans" },
  "/activation-codes": { name: "codes" },
  "/admins": { name: "admins" },
};

export function matchRoute(pathname: string): Route {
  const raw = pathname.split("?")[0] ?? "/";
  const path = raw.length > 1 ? raw.replace(/\/+$/, "") : raw;
  const hit = fixed[path];
  if (hit) return hit;
  const subscription = new RegExp(`^/orgs/(${uuid})/subscription$`, "i").exec(path);
  if (subscription?.[1]) return { name: "subscription", id: subscription[1] };
  const org = new RegExp(`^/orgs/(${uuid})$`, "i").exec(path);
  if (org?.[1]) return { name: "org", id: org[1] };
  const router = new RegExp(`^/routers/(${uuid})$`, "i").exec(path);
  if (router?.[1]) return { name: "router", id: router[1] };
  return { name: "unknown" };
}
