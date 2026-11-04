import { useState, type FormEvent } from "react";
import { listAdmins, setAdminRole, type PlatformRole } from "../api/console";
import { authFailed, grantAdmin, revokeAdmin } from "../api/platform";
import { useLoad } from "./load";
import { MFAPanel } from "./mfa";
import { useCanWrite } from "./role";
import { dangerButton, fieldClass, formatWhen, message, primaryButton, quietButton } from "./ui";
import { ErrorLine } from "./widgets";

export function AdminsPage({ onForbidden }: { onForbidden: () => void }) {
  const canWrite = useCanWrite();
  const { data, error: loadError, reload } = useLoad(listAdmins, [], onForbidden, "Could not load administrators.");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function run(fn: () => Promise<unknown>, fallback: string) {
    setBusy(true);
    setError(null);
    try {
      await fn();
      reload();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, fallback));
    } finally {
      setBusy(false);
    }
  }

  function onGrant(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const email = String(data.get("email") ?? "").trim().toLowerCase();
    const role = String(data.get("role") ?? "support") as PlatformRole;
    void run(async () => {
      await grantAdmin(email, role);
      form.reset();
    }, "Could not grant platform administrator.");
  }

  return (
    <section className="space-y-6">
      <MFAPanel />
      <div>
        <h2 className="text-lg font-semibold">Platform administrators</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Superadmins can change things. Support is read-only. The last superadmin cannot be demoted or removed. Turn on
          two-step sign-in for every superadmin.
        </p>
      </div>
      <ErrorLine error={loadError ?? error} />
      {canWrite ? (
        <form className="flex flex-wrap items-end gap-3" onSubmit={onGrant}>
          <label className="text-sm">
            <span className="text-muted-foreground">Email of an existing active member</span>
            <input name="email" type="email" required className={fieldClass} />
          </label>
          <label className="text-sm">
            <span className="text-muted-foreground">Role</span>
            <select name="role" className={fieldClass} defaultValue="support">
              <option value="support">Support (read-only)</option>
              <option value="superadmin">Superadmin</option>
            </select>
          </label>
          <button type="submit" className={primaryButton} disabled={busy}>
            Grant
          </button>
        </form>
      ) : null}
      {!data && !loadError ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      <ul className="divide-y divide-border text-sm">
        {(data ?? []).map((row) => (
          <li key={row.user_id} className="flex flex-wrap items-center justify-between gap-3 py-3">
            <span>
              {row.email}
              <span className="ml-2 rounded bg-muted px-1 text-xs">{row.role}</span>
              <span className={`ml-2 text-xs ${row.mfa_enrolled ? "text-primary" : "text-destructive"}`}>
                {row.mfa_enrolled ? "two-step on" : "two-step off"}
              </span>
              {row.status !== "active" ? <span className="ml-2 text-xs text-muted-foreground">{row.status}</span> : null}
              <span className="mt-1 block text-xs text-muted-foreground">
                Last sign-in {formatWhen(row.last_login_at)} · <span className="font-mono">{row.user_id}</span>
              </span>
            </span>
            {canWrite ? (
              <span className="flex gap-2">
                <button
                  type="button"
                  className={quietButton}
                  disabled={busy}
                  onClick={() =>
                    void run(
                      () => setAdminRole(row.user_id, row.role === "superadmin" ? "support" : "superadmin"),
                      "Could not change the role.",
                    )
                  }
                >
                  {row.role === "superadmin" ? "Make support" : "Make superadmin"}
                </button>
                <button
                  type="button"
                  className={dangerButton}
                  disabled={busy}
                  onClick={() => void run(() => revokeAdmin(row.user_id), "Could not revoke platform administrator.")}
                >
                  Revoke
                </button>
              </span>
            ) : null}
          </li>
        ))}
      </ul>
    </section>
  );
}
