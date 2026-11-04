import { useEffect, useState } from "react";
import { getMe, type PlatformRole } from "../api/console";
import { AdminsPage } from "./admins";
import { AuditPage } from "./audit";
import { HealthPage } from "./health";
import { DashboardPage } from "./dashboard";
import { FleetPage, RouterPage } from "./fleet";
import { RoleContext } from "./role";
import { UsersPage } from "./users";
import { ActivationPage } from "./activation";
import { DirectoryPage } from "./directory";
import { matchRoute } from "./match";
import { go } from "./nav";
import { OrgPage } from "./org";
import { PlansPage } from "./plans";
import { SubscriptionPage } from "./subscription";
import { quietButton } from "./ui";

const links = [
  { href: "/", label: "Overview" },
  { href: "/orgs", label: "Organizations" },
  { href: "/fleet", label: "Fleet" },
  { href: "/users", label: "Users" },
  { href: "/audit", label: "Audit log" },
  { href: "/health", label: "Health" },
  { href: "/plans", label: "Plans" },
  { href: "/activation-codes", label: "Activation codes" },
  { href: "/admins", label: "Administrators" },
];

export function Console({
  path,
  navigate,
  pending,
  onSignOut,
  onForbidden,
}: {
  path: string;
  navigate: (to: string) => void;
  pending: boolean;
  onSignOut: () => void;
  onForbidden: () => void;
}) {
  const route = matchRoute(path);
  const [role, setRole] = useState<PlatformRole | "">("");
  useEffect(() => {
    let cancel = false;
    getMe()
      .then((me) => {
        if (!cancel) setRole(me.role);
      })
      .catch(() => {
        if (!cancel) setRole("");
      });
    return () => {
      cancel = true;
    };
  }, []);
  return (
    <RoleContext.Provider value={role}>
    <div className="min-h-screen bg-background text-foreground">
      <header className="border-b border-border">
        <div className="mx-auto flex w-full max-w-5xl flex-wrap items-center gap-4 px-6 py-4">
          <p className="text-sm font-medium text-primary">Syntropy</p>
          <nav className="flex flex-wrap gap-4 text-sm">
            {links.map((link) => (
              <a key={link.href} href={link.href} onClick={go(navigate, link.href)} className="text-foreground">
                {link.label}
              </a>
            ))}
          </nav>
          {role ? <span className="ml-auto rounded bg-muted px-2 py-1 text-xs">{role}</span> : null}
          <button type="button" className={`${quietButton} ${role ? "" : "ml-auto"}`} disabled={pending} onClick={onSignOut}>
            Sign out
          </button>
        </div>
      </header>
      <main className="mx-auto w-full max-w-5xl px-6 py-8">
        {route.name === "home" ? <DashboardPage navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "orgs" ? <DirectoryPage navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "fleet" ? <FleetPage navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "router" ? <RouterPage id={route.id} navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "users" ? <UsersPage navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "audit" ? <AuditPage navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "health" ? <HealthPage onForbidden={onForbidden} /> : null}
        {route.name === "plans" ? <PlansPage onForbidden={onForbidden} /> : null}
        {route.name === "codes" ? <ActivationPage onForbidden={onForbidden} /> : null}
        {route.name === "admins" ? <AdminsPage onForbidden={onForbidden} /> : null}
        {route.name === "org" ? <OrgPage id={route.id} navigate={navigate} onForbidden={onForbidden} /> : null}
        {route.name === "subscription" ? (
          <SubscriptionPage id={route.id} navigate={navigate} onForbidden={onForbidden} />
        ) : null}
        {route.name === "unknown" || route.name === "setup" ? (
          <p className="text-sm text-muted-foreground">That page is not in the system console.</p>
        ) : null}
      </main>
    </div>
    </RoleContext.Provider>
  );
}
