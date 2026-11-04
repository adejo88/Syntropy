import { useEffect, useState } from "react";
import { authFailed, listOrgs, purgeDaysLeft, type OrgRow } from "../api/platform";
import { go } from "./nav";
import { CreateOrgForm } from "./lifecycle";
import { useCanWrite } from "./role";
import { quietButton, message } from "./ui";

export function DirectoryPage({
  navigate,
  onForbidden,
}: {
  navigate: (to: string) => void;
  onForbidden: () => void;
}) {
  const [rows, setRows] = useState<OrgRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const canWrite = useCanWrite();
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    let cancel = false;
    listOrgs()
      .then((orgs) => {
        if (!cancel) setRows(orgs);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load organizations."));
        setRows([]);
      });
    return () => {
      cancel = true;
    };
  }, [onForbidden]);

  return (
    <section>
      <h2 className="text-lg font-semibold">Organizations</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        Company status is separate from the platform subscription.
      </p>
      {canWrite ? (
        <button type="button" className={`mt-3 ${quietButton}`} onClick={() => setCreating((v) => !v)}>
          {creating ? "Cancel" : "New organization"}
        </button>
      ) : null}
      {creating ? <CreateOrgForm onCreated={(id) => navigate(`/orgs/${id}`)} /> : null}
      {error ? (
        <p role="alert" className="mt-4 text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {rows === null ? <p className="mt-6 text-sm text-muted-foreground">Loading…</p> : null}
      {rows && rows.length === 0 && !error ? (
        <p className="mt-6 text-sm text-muted-foreground">No organizations.</p>
      ) : null}
      {rows && rows.length > 0 ? (
        <div className="mt-6 overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-muted-foreground">
              <tr className="border-b border-border">
                <th className="py-2 pr-4 font-medium">Name</th>
                <th className="py-2 pr-4 font-medium">Status</th>
                <th className="py-2 font-medium">Subscription</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((org) => (
                <tr key={org.id} className="border-b border-border">
                  <td className="py-3 pr-4">
                    <a
                      href={`/orgs/${org.id}`}
                      onClick={go(navigate, `/orgs/${org.id}`)}
                      className="font-medium text-primary"
                    >
                      {org.name}
                    </a>
                  </td>
                  <td className="py-3 pr-4">
                    {org.status}
                    {purgeDaysLeft(org) !== null ? ` · purge in ${purgeDaysLeft(org)}d` : null}
                    {org.purged_at ? " · purged" : null}
                  </td>
                  <td className="py-3">{org.subscription_status ?? "none"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </section>
  );
}
