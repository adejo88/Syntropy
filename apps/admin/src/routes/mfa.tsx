import { useEffect, useState } from "react";
import { confirmMFA, disableMFA, enrollMFA, getMFA, type MFAEnrollment, type MFAStatus } from "../api/mfa";
import { fieldClass, message, primaryButton, quietButton } from "./ui";

// FR-50: optional TOTP for your own platform account.
export function MFAPanel() {
  const [status, setStatus] = useState<MFAStatus | null>(null);
  const [enrollment, setEnrollment] = useState<MFAEnrollment | null>(null);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const refresh = () => getMFA().then(setStatus).catch((e: unknown) => setNote(message(e, "Could not read MFA.")));
  useEffect(() => {
    void refresh();
  }, []);
  const run = async (fn: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setNote(null);
    try {
      await fn();
      setNote(done);
      setCode("");
      await refresh();
    } catch (e) {
      setNote(message(e, "That did not work."));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="mb-8 space-y-2 rounded-md border border-border p-4 text-sm">
      <h3 className="font-medium">Your two-step sign-in</h3>
      {status === null ? <p className="text-muted-foreground">Loading…</p> : null}
      {status?.enabled ? <p>On. Sign-in asks for a code from your authenticator app.</p> : null}
      {status && !status.enabled && !enrollment ? (
        <button type="button" className={quietButton} disabled={busy} onClick={() => void run(async () => setEnrollment(await enrollMFA()), "Add the key to your app, then enter a code.")}>
          Turn on authenticator app
        </button>
      ) : null}
      {enrollment && !status?.enabled ? (
        <div className="space-y-1">
          <p>Add this key in your authenticator app (it is shown only now):</p>
          <code className="block break-all rounded bg-muted px-2 py-1">{enrollment.secret}</code>
          <a className="text-primary" href={enrollment.otpauth_uri}>Open in authenticator app</a>
        </div>
      ) : null}
      {(enrollment && !status?.enabled) || status?.enabled ? (
        <div className="flex flex-wrap items-end gap-2">
          <label>
            <span className="text-muted-foreground">6-digit code</span>
            <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" maxLength={6} autoComplete="one-time-code" className={fieldClass} />
          </label>
          {status?.enabled ? (
            <button type="button" className={quietButton} disabled={busy || code.length !== 6} onClick={() => void run(() => disableMFA(code), "Turned off.")}>
              Turn off
            </button>
          ) : (
            <button type="button" className={primaryButton} disabled={busy || code.length !== 6} onClick={() => void run(async () => { await confirmMFA(code); setEnrollment(null); }, "Turned on.")}>
              Confirm
            </button>
          )}
        </div>
      ) : null}
      {note ? <p role="status">{note}</p> : null}
    </div>
  );
}
