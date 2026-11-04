import { useState, type FormEvent } from "react";
import { listAudit, type AuditFilter } from "../api/console";
import { useLoad } from "./load";
import { go } from "./nav";
import { fieldClass, formatWhen, primaryButton } from "./ui";
import { ErrorLine, Pager } from "./widgets";

function toISO(local: string): string | undefined {
  if (!local) return undefined;
  const d = new Date(local);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

export function AuditPage({
  navigate,
  onForbidden,
  orgID,
}: {
  navigate: (to: string) => void;
  onForbidden: () => void;
  orgID?: string;
}) {
  const [filter, setFilter] = useState<AuditFilter>({ org_id: orgID, limit: 50, offset: 0 });
  const { data, error } = useLoad(() => listAudit(filter), [JSON.stringify(filter)], onForbidden, "Could not load the audit log.");

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const text = (key: string) => String(form.get(key) ?? "").trim() || undefined;
    setFilter({
      org_id: orgID ?? text("org_id"),
      actor: text("actor"),
      action: text("action"),
      from: toISO(String(form.get("from") ?? "")),
      to: toISO(String(form.get("to") ?? "")),
      limit: 50,
      offset: 0,
    });
  }

  return (
    <section className="space-y-4">
      {orgID ? <h3 className="text-sm font-medium">Audit log</h3> : <h2 className="text-lg font-semibold">Audit log</h2>}
      <p className="text-sm text-muted-foreground">Read-only. Entries are hash-chained and cannot be edited from the console.</p>
      <form className="grid grid-cols-1 gap-3 md:grid-cols-5" onSubmit={onSubmit}>
        <label className="text-sm">
          <span className="text-muted-foreground">Action starts with</span>
          <input name="action" placeholder="platform." className={fieldClass} />
        </label>
        <label className="text-sm">
          <span className="text-muted-foreground">Actor user id</span>
          <input name="actor" className={fieldClass} />
        </label>
        {orgID ? null : (
          <label className="text-sm">
            <span className="text-muted-foreground">Organization id</span>
            <input name="org_id" className={fieldClass} />
          </label>
        )}
        <label className="text-sm">
          <span className="text-muted-foreground">From</span>
          <input name="from" type="datetime-local" className={fieldClass} />
        </label>
        <label className="text-sm">
          <span className="text-muted-foreground">To</span>
          <input name="to" type="datetime-local" className={fieldClass} />
        </label>
        <div>
          <button type="submit" className={primaryButton}>
            Filter
          </button>
        </div>
      </form>
      <ErrorLine error={error} />
      {!data && !error ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {data && data.items.length === 0 ? <p className="text-sm text-muted-foreground">No entries match.</p> : null}
      {data && data.items.length > 0 ? (
        <ul className="divide-y divide-border text-sm">
          {data.items.map((a) => (
            <li key={a.id} className="py-2">
              <p>
                <span className="font-mono text-xs">{a.action}</span>
                <span className="ml-2 text-muted-foreground">{formatWhen(a.created_at)}</span>
                {a.outcome ? <span className="ml-2 text-xs text-muted-foreground">{a.outcome}</span> : null}
              </p>
              <p className="text-xs text-muted-foreground">
                {a.actor_email ?? a.actor_type ?? "system"}
                {a.org_id && !orgID ? (
                  <>
                    {" · "}
                    <a href={`/orgs/${a.org_id}`} onClick={go(navigate, `/orgs/${a.org_id}`)} className="text-primary">
                      {a.org_name ?? a.org_id}
                    </a>
                  </>
                ) : null}
                {a.entity_type ? ` · ${a.entity_type}` : ""}
              </p>
              {a.metadata && JSON.stringify(a.metadata) !== "{}" ? (
                <details>
                  <summary className="cursor-pointer text-xs text-primary">Details</summary>
                  <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 text-xs">{JSON.stringify(a.metadata, null, 2)}</pre>
                </details>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
      {data ? (
        <Pager total={data.total} limit={data.limit} offset={data.offset} onOffset={(offset) => setFilter({ ...filter, offset })} />
      ) : null}
    </section>
  );
}
