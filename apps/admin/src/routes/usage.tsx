import { useState, type FormEvent } from "react";
import { clearLimits, getUsage, setLimits } from "../api/console";
import { limitState } from "../api/limits";
import { authFailed } from "../api/platform";
import { useLoad } from "./load";
import { useCanWrite } from "./role";
import { fieldClass, formatWhen, message, primaryButton, quietButton } from "./ui";
import { ErrorLine } from "./widgets";

function cap(used: number, max: number | null) {
  const text = max == null ? `${used}` : `${used} / ${max}`;
  const state = limitState(used, max);
  if (state === "at" || state === "over") {
    return (
      <span className="font-medium text-destructive">
        {text} <span className="rounded border border-destructive px-1 text-xs">{state === "at" ? "at limit" : "over limit"}</span>
      </span>
    );
  }
  return text;
}

function optInt(raw: FormDataEntryValue | null): number | null {
  const text = String(raw ?? "").trim();
  if (!text) return null;
  const n = Number(text);
  return Number.isInteger(n) ? n : NaN;
}

export function UsagePanel({ orgID, onForbidden }: { orgID: string; onForbidden: () => void }) {
  const canWrite = useCanWrite();
  const { data, error: loadError, reload, setData } = useLoad(() => getUsage(orgID), [orgID], onForbidden, "Could not load usage.");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSet(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const maxSites = optInt(form.get("max_sites"));
    const maxRouters = optInt(form.get("max_routers"));
    const reason = String(form.get("reason") ?? "").trim();
    const expires = String(form.get("expires_at") ?? "");
    if (Number.isNaN(maxSites) || Number.isNaN(maxRouters)) {
      setError("Limits must be whole numbers.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      setData(
        await setLimits(orgID, {
          max_sites: maxSites,
          max_routers: maxRouters,
          reason,
          expires_at: expires ? new Date(expires).toISOString() : null,
        }),
      );
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not set limits."));
    } finally {
      setBusy(false);
    }
  }

  async function onClear() {
    setBusy(true);
    setError(null);
    try {
      await clearLimits(orgID);
      reload();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not clear limits."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-3">
      <h3 className="text-sm font-medium">Usage and limits</h3>
      <ErrorLine error={loadError ?? error} />
      {data ? (
        <>
          <dl className="grid grid-cols-2 gap-2 text-sm md:grid-cols-4">
            <div><dt className="text-xs text-muted-foreground">Sites</dt><dd>{cap(data.sites, data.max_sites)}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Routers</dt><dd>{cap(data.routers, data.max_routers)} ({data.routers_online} online)</dd></div>
            <div><dt className="text-xs text-muted-foreground">Members</dt><dd>{data.members}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Active sessions</dt><dd>{data.active_sessions}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Vouchers</dt><dd>{data.vouchers_total}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Sold, 30 d</dt><dd>{data.vouchers_sold_30d}</dd></div>
            <div><dt className="text-xs text-muted-foreground">Plan</dt><dd>{data.plan_code ?? "none"}</dd></div>
          </dl>
          {data.override ? (
            <p className="text-sm">
              Override: {data.override.max_sites ?? "plan"} sites, {data.override.max_routers ?? "plan"} routers. Reason “{data.override.reason}”.
              {data.override.expires_at ? ` Expires ${formatWhen(data.override.expires_at)}.` : " No expiry."}
            </p>
          ) : (
            <p className="text-sm text-muted-foreground">Plan limits apply.</p>
          )}
          <p className="text-xs text-muted-foreground">
            Lowering a limit never removes existing sites or routers. It only blocks new ones.
          </p>
          {canWrite ? (
            <form className="grid grid-cols-1 gap-3 md:grid-cols-5" onSubmit={(e) => void onSet(e)}>
              <label className="text-sm"><span className="text-muted-foreground">Max sites</span><input name="max_sites" inputMode="numeric" className={fieldClass} /></label>
              <label className="text-sm"><span className="text-muted-foreground">Max routers</span><input name="max_routers" inputMode="numeric" className={fieldClass} /></label>
              <label className="text-sm md:col-span-2"><span className="text-muted-foreground">Reason</span><input name="reason" required minLength={3} maxLength={500} className={fieldClass} /></label>
              <label className="text-sm"><span className="text-muted-foreground">Expires (optional)</span><input name="expires_at" type="datetime-local" className={fieldClass} /></label>
              <div className="flex gap-2">
                <button type="submit" className={primaryButton} disabled={busy}>Set override</button>
                {data.override ? <button type="button" className={quietButton} disabled={busy} onClick={() => void onClear()}>Clear</button> : null}
              </div>
            </form>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
