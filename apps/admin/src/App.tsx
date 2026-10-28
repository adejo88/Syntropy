import { useEffect, useState, type FormEvent } from "react";
import { login, logout, restoreSession } from "./api/client";

type Phase =
  | { kind: "checking" }
  | { kind: "form"; error: string | null }
  | { kind: "refused" }
  | { kind: "shell" };

export function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "checking" });
  const [pending, setPending] = useState(false);

  useEffect(() => {
    let cancelled = false;
    void restoreSession().then((ok) => {
      if (cancelled) return;
      setPhase(ok ? { kind: "shell" } : { kind: "form", error: null });
    });
    return () => {
      cancelled = true;
    };
  }, []);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const email = String(form.get("email") ?? "").trim().toLowerCase();
    const password = String(form.get("password") ?? "");
    setPending(true);
    const result = await login(email, password);
    setPending(false);
    if (result.ok) {
      setPhase({ kind: "shell" });
      return;
    }
    if (result.kind === "refused") {
      setPhase({ kind: "refused" });
      return;
    }
    setPhase({ kind: "form", error: result.message });
  }

  async function onSignOut() {
    setPending(true);
    await logout();
    setPending(false);
    setPhase({ kind: "form", error: null });
  }

  return (
    <div className="min-h-screen bg-background text-foreground">
      <main className="mx-auto flex min-h-screen w-full max-w-md flex-col justify-center px-6 py-16">
        <p className="text-sm font-medium text-primary">Syntropy</p>
        <h1 className="mt-2 text-2xl font-semibold tracking-tight">System console</h1>
        {phase.kind === "checking" ? (
          <p className="mt-8 text-sm text-muted-foreground">Checking session…</p>
        ) : null}
        {phase.kind === "form" ? (
          <form className="mt-8 space-y-4" onSubmit={onSubmit}>
            <label className="block text-sm">
              <span className="text-muted-foreground">Email</span>
              <input
                name="email"
                type="email"
                autoComplete="username"
                required
                className="mt-1 w-full rounded-md border border-input bg-card px-3 py-2 text-foreground outline-none ring-ring focus:ring-2"
              />
            </label>
            <label className="block text-sm">
              <span className="text-muted-foreground">Password</span>
              <input
                name="password"
                type="password"
                autoComplete="current-password"
                required
                className="mt-1 w-full rounded-md border border-input bg-card px-3 py-2 text-foreground outline-none ring-ring focus:ring-2"
              />
            </label>
            {phase.error ? (
              <p role="alert" className="text-sm text-destructive">
                {phase.error}
              </p>
            ) : null}
            <button
              type="submit"
              disabled={pending}
              className="w-full rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground disabled:opacity-60"
            >
              {pending ? "Signing in…" : "Sign in"}
            </button>
          </form>
        ) : null}
        {phase.kind === "refused" ? (
          <div className="mt-8 space-y-4">
            <p role="alert" className="text-sm text-foreground">
              This sign-in is not a Syntropy system administrator. The system
              console does not open an organization home.
            </p>
            <button
              type="button"
              className="rounded-md border border-border bg-card px-3 py-2 text-sm"
              onClick={() => setPhase({ kind: "form", error: null })}
            >
              Use a different sign-in
            </button>
          </div>
        ) : null}
        {phase.kind === "shell" ? (
          <div className="mt-8 space-y-4">
            <p className="text-sm text-muted-foreground">
              Signed in. This shell does not list organizations, subscriptions,
              or activation codes.
            </p>
            <button
              type="button"
              disabled={pending}
              onClick={() => void onSignOut()}
              className="rounded-md border border-border bg-card px-3 py-2 text-sm disabled:opacity-60"
            >
              Sign out
            </button>
          </div>
        ) : null}
      </main>
    </div>
  );
}
