import { useState } from "react";
import { issueReset, lockUser, revokeSessions, unlockUser, type ResetResult } from "../api/lifecycle";
import { fieldClass, message, quietButton, dangerButton } from "./ui";

// FR-54/55: lock, unlock, reset link (shown once when email is off), revoke.
export function UserActions({ id, status, onChanged }: { id: string; status: string; onChanged: () => void }) {
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [reset, setReset] = useState<ResetResult | null>(null);
  const run = async (fn: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setNote(null);
    try {
      await fn();
      setNote(done);
      onChanged();
    } catch (e) {
      setNote(message(e, "That did not work."));
    } finally {
      setBusy(false);
    }
  };
  const hasReason = reason.trim().length >= 3;
  return (
    <div className="mt-2 space-y-2 text-xs">
      <div className="flex flex-wrap items-end gap-2">
        <label>
          <span className="text-muted-foreground">Reason (lock/unlock)</span>
          <input value={reason} onChange={(e) => setReason(e.target.value)} className={fieldClass} />
        </label>
        {status === "active" ? (
          <button type="button" className={dangerButton} disabled={busy || !hasReason} onClick={() => void run(() => lockUser(id, reason.trim()), "Locked. Sessions revoked.")}>
            Lock
          </button>
        ) : (
          <button type="button" className={quietButton} disabled={busy || !hasReason} onClick={() => void run(() => unlockUser(id, reason.trim()), "Unlocked.")}>
            Unlock
          </button>
        )}
        <button type="button" className={quietButton} disabled={busy} onClick={() => void run(() => revokeSessions(id), "All sessions revoked.")}>
          Revoke sessions
        </button>
        <button type="button" className={quietButton} disabled={busy || status !== "active"} onClick={() => void run(async () => setReset(await issueReset(id)), "Reset issued. The current password works until the link is used.")}>
          Reset link
        </button>
      </div>
      {reset?.delivery === "console_link" && reset.reset_url ? (
        <div>
          <p>Send this link to the user now. It works once and is not shown again.</p>
          <input readOnly value={reset.reset_url} className={fieldClass} onFocus={(e) => e.target.select()} />
        </div>
      ) : null}
      {reset?.delivery === "email" ? <p>The reset link was emailed to the user.</p> : null}
      {note ? <p role="status">{note}</p> : null}
    </div>
  );
}
