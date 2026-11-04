import { useState, type FormEvent } from "react";
import { searchUsers, type UserRow } from "../api/console";
import { authFailed } from "../api/platform";
import { go } from "./nav";
import { useCanWrite } from "./role";
import { UserActions } from "./user-actions";
import { fieldClass, formatWhen, message, primaryButton } from "./ui";
import { ErrorLine } from "./widgets";

export function UsersPage({ navigate, onForbidden }: { navigate: (to: string) => void; onForbidden: () => void }) {
  const [rows, setRows] = useState<UserRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [lastQ, setLastQ] = useState("");
  const canWrite = useCanWrite();

  async function run(q: string) {
    setLastQ(q);
    setBusy(true);
    setError(null);
    try {
      setRows(await searchUsers(q));
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not search users."));
    } finally {
      setBusy(false);
    }
  }

  function onSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void run(String(new FormData(event.currentTarget).get("q") ?? "").trim());
  }

  return (
    <section className="space-y-4">
      <h2 className="text-lg font-semibold">Users</h2>
      <p className="text-sm text-muted-foreground">Search by email or name prefix, or paste a user id.</p>
      <form className="flex flex-wrap items-end gap-3" onSubmit={onSearch}>
        <label className="text-sm">
          <span className="text-muted-foreground">Search</span>
          <input name="q" className={fieldClass} autoComplete="off" />
        </label>
        <button type="submit" className={primaryButton} disabled={busy}>
          Search
        </button>
      </form>
      <ErrorLine error={error} />
      {rows && rows.length === 0 ? <p className="text-sm text-muted-foreground">No users match.</p> : null}
      {rows && rows.length > 0 ? (
        <ul className="divide-y divide-border text-sm">
          {rows.map((u) => (
            <li key={u.id} className="py-3">
              <p>
                {u.email}
                {u.display_name ? <span className="text-muted-foreground"> · {u.display_name}</span> : null}
                <span className="ml-2 text-xs text-muted-foreground">{u.status}</span>
                {u.is_platform_admin ? <span className="ml-2 rounded bg-muted px-1 text-xs">{u.platform_role ?? "admin"}</span> : null}
              </p>
              <p className="font-mono text-xs text-muted-foreground">{u.id}</p>
              <p className="text-xs text-muted-foreground">Last sign-in {formatWhen(u.last_login_at)}</p>
              <ul className="mt-1 text-xs">
                {u.memberships.map((m) => (
                  <li key={m.org_id}>
                    <a href={`/orgs/${m.org_id}`} onClick={go(navigate, `/orgs/${m.org_id}`)} className="text-primary">
                      {m.org_name}
                    </a>{" "}
                    · {m.role} · {m.status}
                  </li>
                ))}
              </ul>
              {canWrite ? <UserActions id={u.id} status={u.status} onChanged={() => void run(lastQ)} /> : null}
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
