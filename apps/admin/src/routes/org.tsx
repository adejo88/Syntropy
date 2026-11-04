import { useEffect, useState } from "react";
import {
  authFailed,
  endSupport,
  getOrg,
  isProtectedOrg,
  openSupport,
  setOrgStatus,
  type OrgRow,
  type SupportView,
} from "../api/platform";
import { clearSupportSession, currentSupport } from "../api/session";
import { AuditPage } from "./audit";
import { FleetPage } from "./fleet";
import { OrgEditPanel } from "./lifecycle";
import { go } from "./nav";
import { useCanWrite } from "./role";
import { UsagePanel } from "./usage";
import { dangerButton, fieldClass, message, primaryButton, quietButton } from "./ui";

export function OrgPage({
  id,
  navigate,
  onForbidden,
}: {
  id: string;
  navigate: (to: string) => void;
  onForbidden: () => void;
}) {
  const [org, setOrg] = useState<OrgRow | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmName, setConfirmName] = useState("");
  const [busy, setBusy] = useState(false);
  const [support, setSupport] = useState<SupportView | null>(null);
  const protectedOrg = isProtectedOrg(id);
  const canWrite = useCanWrite();

  useEffect(() => {
    let cancel = false;
    setOrg(null);
    setError(null);
    setSupport(null);
    getOrg(id)
      .then((row) => {
        if (!cancel) setOrg(row);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the organization."));
      });
    return () => {
      cancel = true;
      const open = currentSupport();
      if (open?.orgID === id) {
        void endSupport(id).catch(() => clearSupportSession());
      }
    };
  }, [id, onForbidden]);

  async function change(action: "suspend" | "restore" | "delete") {
    if (!org) return;
    if (confirmName !== org.name) {
      setError("Type the organization name to confirm.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await setOrgStatus(id, action, confirmName);
      setOrg(await getOrg(id));
      setConfirmName("");
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not update the organization."));
    } finally {
      setBusy(false);
    }
  }

  async function start() {
    setBusy(true);
    setError(null);
    try {
      setSupport(await openSupport(id));
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not open a support session."));
    } finally {
      setBusy(false);
    }
  }

  async function stop() {
    setBusy(true);
    setError(null);
    try {
      await endSupport(id);
      setSupport(null);
    } catch (err) {
      clearSupportSession();
      setSupport(null);
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not end the support session."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-8">
      <div>
        <a href="/orgs" onClick={go(navigate, "/orgs")} className="text-sm text-primary">
          Organizations
        </a>
        <h2 className="mt-2 text-lg font-semibold">{org?.name ?? "Organization"}</h2>
        {org ? (
          <p className="mt-1 text-sm text-muted-foreground">
            Status {org.status}. Subscription {org.subscription_status ?? "none"}.
          </p>
        ) : null}
        <a
          href={`/orgs/${id}/subscription`}
          onClick={go(navigate, `/orgs/${id}/subscription`)}
          className="mt-3 inline-block text-sm text-primary"
        >
          View subscription
        </a>
      </div>
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {!org && !error ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {org ? <UsagePanel orgID={id} onForbidden={onForbidden} /> : null}
      {org ? <FleetPage orgID={id} navigate={navigate} onForbidden={onForbidden} /> : null}
      {org && canWrite ? (
        <OrgEditPanel
          key={org.name}
          orgID={id}
          orgName={org.name}
          onChanged={() => void getOrg(id).then(setOrg).catch(() => undefined)}
        />
      ) : null}
      {org && canWrite ? (
        <div className="space-y-3">
          <h3 className="text-sm font-medium">Organization status</h3>
          <p className="text-sm text-muted-foreground">
            Suspend, restore, and delete change organizations.status. They do not change the
            subscription.
          </p>
          {protectedOrg ? (
            <p className="text-sm">This organization cannot be suspended or deleted.</p>
          ) : (
            <label className="block text-sm">
              <span className="text-muted-foreground">Type {org.name} to confirm</span>
              <input
                value={confirmName}
                onChange={(event) => setConfirmName(event.target.value)}
                className={fieldClass}
                autoComplete="off"
              />
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            {org.status === "active" && !protectedOrg ? (
              <button type="button" className={dangerButton} disabled={busy} onClick={() => void change("suspend")}>
                Suspend
              </button>
            ) : null}
            {org.status !== "active" ? (
              <button type="button" className={primaryButton} disabled={busy} onClick={() => void change("restore")}>
                Restore
              </button>
            ) : null}
            {org.status !== "deleted" && !protectedOrg ? (
              <button type="button" className={dangerButton} disabled={busy} onClick={() => void change("delete")}>
                Delete
              </button>
            ) : null}
          </div>
        </div>
      ) : null}
      {canWrite ? (
      <div className="space-y-3">
        <h3 className="text-sm font-medium">Read-only support</h3>
        <p className="text-sm text-muted-foreground">
          The support token reads this organization only. It cannot suspend, export, mint, or invite.
          The platform sign-in stays in place.
        </p>
        {support ? (
          <div className="space-y-3 text-sm">
            <p>
              {support.name} · {support.status}
            </p>
            <div>
              <p className="font-medium">Sites</p>
              {support.sites.length === 0 ? <p className="text-muted-foreground">No sites.</p> : null}
              <ul>
                {support.sites.map((site) => (
                  <li key={site.id}>{site.name}</li>
                ))}
              </ul>
            </div>
            <div>
              <p className="font-medium">Routers</p>
              {support.routers.length === 0 ? <p className="text-muted-foreground">No routers.</p> : null}
              <ul>
                {support.routers.map((router) => (
                  <li key={router.id}>
                    {router.name} · {router.status}
                  </li>
                ))}
              </ul>
            </div>
            <button type="button" className={quietButton} disabled={busy} onClick={() => void stop()}>
              End support session
            </button>
          </div>
        ) : (
          <button type="button" className={primaryButton} disabled={busy || !org} onClick={() => void start()}>
            Open read-only support
          </button>
        )}
      </div>
      ) : null}
      {org ? <AuditPage orgID={id} navigate={navigate} onForbidden={onForbidden} /> : null}
    </section>
  );
}
