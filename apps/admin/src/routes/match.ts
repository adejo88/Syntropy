const uuid = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";

export type Route =
  | { name: "setup" }
  | { name: "home" }
  | { name: "plans" }
  | { name: "codes" }
  | { name: "admins" }
  | { name: "org"; id: string }
  | { name: "subscription"; id: string }
  | { name: "unknown" };

export function matchRoute(pathname: string): Route {
  const raw = pathname.split("?")[0] ?? "/";
  const path = raw.length > 1 ? raw.replace(/\/+$/, "") : raw;
  if (path === "/setup") return { name: "setup" };
  if (path === "/" || path === "") return { name: "home" };
  if (path === "/plans") return { name: "plans" };
  if (path === "/activation-codes") return { name: "codes" };
  if (path === "/admins") return { name: "admins" };
  const subscription = new RegExp(`^/orgs/(${uuid})/subscription$`, "i").exec(path);
  if (subscription?.[1]) return { name: "subscription", id: subscription[1] };
  const org = new RegExp(`^/orgs/(${uuid})$`, "i").exec(path);
  if (org?.[1]) return { name: "org", id: org[1] };
  return { name: "unknown" };
}
