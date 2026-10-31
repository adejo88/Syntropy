import { useState, type FormEvent } from "react";
import { authFailed, grantAdmin, revokeAdmin } from "../api/platform";
import { getAccessToken } from "../api/session";
import { tokenIdentity } from "../api/plat";
import { dangerButton, fieldClass, message, primaryButton } from "./ui";

type AdminRow = { user_id: string; email: string };

function signedInAdmin(): AdminRow[] {
  const token = getAccessToken();
  if (!token) return [];
  const who = tokenIdentity(token);
  if (!who) return [];
  return [{ user_id: who.sub, email: who.email || "This sign-in" }];
}

export function AdminsPage({ onForbidden }: { onForbidden: () => void }) {
  const [rows, setRows] = useState<AdminRow[]>(signedInAdmin);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onGrant(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = String(new FormData(event.currentTarget).get("email") ?? "").trim().toLowerCase();
    setBusy(true);
    setError(null);
    try {
      const granted = await grantAdmin(email);
      setRows((current) => {
        if (current.some((row) => row.user_id === granted.user_id)) return current;
        return [...current, { user_id: granted.user_id, email }];
      });
      event.currentTarget.reset();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not grant platform administrator."));
    } finally {
      setBusy(false);
    }
  }

  async function onRevoke(userID: string) {
    setBusy(true);
    setError(null);
    try {
      await revokeAdmin(userID);
      setRows((current) => current.filter((row) => row.user_id !== userID));
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not revoke platform administrator."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold">Platform administrators</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Grant the flag to an existing active member. The last administrator cannot be removed.
        </p>
      </div>
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
      <form className="flex flex-wrap items-end gap-3" onSubmit={(event) => void onGrant(event)}>
        <label className="text-sm">
          <span className="text-muted-foreground">Email</span>
          <input name="email" type="email" required className={fieldClass} />
        </label>
        <button type="submit" className={primaryButton} disabled={busy}>
          Grant
        </button>
      </form>
      <ul className="divide-y divide-border text-sm">
        {rows.map((row) => (
          <li key={row.user_id} className="flex items-center justify-between gap-3 py-3">
            <span>
              {row.email}
              <span className="mt-1 block font-mono text-xs text-muted-foreground">{row.user_id}</span>
            </span>
            <button type="button" className={dangerButton} disabled={busy} onClick={() => void onRevoke(row.user_id)}>
              Revoke
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
