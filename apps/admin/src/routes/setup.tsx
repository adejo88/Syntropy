import { useState, type FormEvent } from "react";
import { completeSetup } from "../api/platform";
import { go } from "./nav";
import { fieldClass, message, primaryButton } from "./ui";

export function SetupPage({ navigate }: { navigate: (to: string) => void }) {
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  // FR-58: the seed logs /setup?t=<token>. Read it once and drop it from the
  // address bar so it is not kept in history.
  const [initialToken] = useState(() => {
    const t = new URLSearchParams(window.location.search).get("t") ?? "";
    if (t) window.history.replaceState(null, "", window.location.pathname);
    return t;
  });

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const token = String(form.get("token") ?? "").trim();
    const password = String(form.get("password") ?? "");
    setBusy(true);
    setError(null);
    try {
      await completeSetup(token, password);
      setDone(true);
    } catch (err) {
      setError(message(err, "Setup failed."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-screen w-full max-w-md flex-col justify-center px-6 py-16">
      <p className="text-sm font-medium text-primary">Syntropy</p>
      <h1 className="mt-2 text-2xl font-semibold tracking-tight">Set the system password</h1>
      <p className="mt-2 text-sm text-muted-foreground">
        One-time setup token from the API log. This page does not create an organization.
      </p>
      {done ? (
        <div className="mt-8 space-y-4">
          <p className="text-sm">Password set. The setup link is now dead.</p>
          <a href="/" onClick={go(navigate, "/")} className="text-sm text-primary">
            Sign in
          </a>
        </div>
      ) : (
        <form className="mt-8 space-y-4" onSubmit={(event) => void onSubmit(event)}>
          <label className="block text-sm">
            <span className="text-muted-foreground">Setup token</span>
            <input name="token" required autoComplete="off" defaultValue={initialToken} className={fieldClass} />
          </label>
          <label className="block text-sm">
            <span className="text-muted-foreground">Password</span>
            <input
              name="password"
              type="password"
              required
              minLength={10}
              autoComplete="new-password"
              className={fieldClass}
            />
          </label>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
          <button type="submit" className={`${primaryButton} w-full`} disabled={busy}>
            {busy ? "Saving…" : "Set password"}
          </button>
        </form>
      )}
    </main>
  );
}
