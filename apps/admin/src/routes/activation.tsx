import { useEffect, useState, type FormEvent } from "react";
import {
  authFailed,
  listActivationCodes,
  mintActivationCodes,
  voidActivationCode,
  type ActivationCodeRow,
} from "../api/platform";
import { dangerButton, fieldClass, formatWhen, message, primaryButton, quietButton } from "./ui";

export function ActivationPage({ onForbidden }: { onForbidden: () => void }) {
  const [codes, setCodes] = useState<ActivationCodeRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [minted, setMinted] = useState<Array<{ id: string; code: string; expires_at: string }>>([]);

  async function load() {
    try {
      setCodes(await listActivationCodes());
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not load activation codes."));
      setCodes([]);
    }
  }

  useEffect(() => {
    let cancel = false;
    listActivationCodes()
      .then((rows) => {
        if (!cancel) setCodes(rows);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load activation codes."));
        setCodes([]);
      });
    return () => {
      cancel = true;
    };
  }, [onForbidden]);

  async function onMint(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const count = Math.max(1, Math.min(50, Number(form.get("count")) || 1));
    const days = Math.max(1, Math.min(365, Number(form.get("days")) || 30));
    const note = String(form.get("note") ?? "").trim();
    setBusy(true);
    setError(null);
    try {
      const created = await mintActivationCodes({
        count,
        expires_in_days: days,
        note: note || undefined,
      });
      setMinted(created);
      await load();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not mint codes."));
    } finally {
      setBusy(false);
    }
  }

  async function onVoid(id: string) {
    setBusy(true);
    setError(null);
    try {
      await voidActivationCode(id);
      await load();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not void the code."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="space-y-8">
      <div>
        <h2 className="text-lg font-semibold">Activation codes</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Full codes are shown once, when they are minted. The list keeps a masked hint.
        </p>
      </div>
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
      <form className="grid gap-3 sm:grid-cols-3" onSubmit={(event) => void onMint(event)}>
        <label className="text-sm">
          <span className="text-muted-foreground">How many (1–50)</span>
          <input name="count" type="number" min={1} max={50} defaultValue={1} className={fieldClass} />
        </label>
        <label className="text-sm">
          <span className="text-muted-foreground">Valid for days</span>
          <input name="days" type="number" min={1} max={365} defaultValue={30} className={fieldClass} />
        </label>
        <label className="text-sm sm:col-span-3">
          <span className="text-muted-foreground">Note</span>
          <input name="note" maxLength={200} className={fieldClass} />
        </label>
        <button type="submit" className={primaryButton} disabled={busy}>
          Mint codes
        </button>
      </form>
      {minted.length > 0 ? (
        <div className="space-y-2">
          <p className="text-sm font-medium">Copy these codes now. They are not shown again.</p>
          <textarea
            readOnly
            className={`${fieldClass} font-mono`}
            rows={Math.min(8, minted.length + 1)}
            value={minted.map((code) => code.code).join("\n")}
          />
          <button type="button" className={quietButton} onClick={() => setMinted([])}>
            Hide codes
          </button>
        </div>
      ) : null}
      {codes === null ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {codes && codes.length === 0 ? (
        <p className="text-sm text-muted-foreground">No activation codes yet.</p>
      ) : null}
      {codes && codes.length > 0 ? (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-muted-foreground">
              <tr className="border-b border-border">
                <th className="py-2 pr-4 font-medium">Code</th>
                <th className="py-2 pr-4 font-medium">Note</th>
                <th className="py-2 pr-4 font-medium">Status</th>
                <th className="py-2 pr-4 font-medium">Expires</th>
                <th className="py-2 font-medium">Redeemed</th>
              </tr>
            </thead>
            <tbody>
              {codes.map((code) => (
                <tr key={code.id} className="border-b border-border">
                  <td className="py-3 pr-4 font-mono text-xs">{code.code_hint}</td>
                  <td className="py-3 pr-4">{code.note || "—"}</td>
                  <td className="py-3 pr-4">
                    {code.status}
                    {code.status === "pending" ? (
                      <button
                        type="button"
                        className={`${dangerButton} ml-3`}
                        disabled={busy}
                        onClick={() => void onVoid(code.id)}
                      >
                        Void
                      </button>
                    ) : null}
                  </td>
                  <td className="py-3 pr-4">{formatWhen(code.expires_at)}</td>
                  <td className="py-3">
                    {code.redeemed_org || code.redeemed_email
                      ? `${code.redeemed_org ?? "—"}${code.redeemed_email ? ` · ${code.redeemed_email}` : ""}`
                      : "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </section>
  );
}
