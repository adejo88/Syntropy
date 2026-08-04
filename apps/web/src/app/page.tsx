const apiBase =
  process.env.NEXT_PUBLIC_SYNTROPY_API_BASE ?? "http://localhost:8080";

export default function Home() {
  return (
    <main className="mx-auto flex min-h-full w-full max-w-3xl flex-col justify-center gap-8 px-6 py-24">
      <div className="space-y-3">
        <p className="font-mono text-xs uppercase tracking-[0.2em] text-cyan-400">
          Salanium Technologies
        </p>
        <h1 className="text-4xl font-semibold tracking-tight sm:text-5xl">
          Syntropy
        </h1>
        <p className="text-lg text-zinc-400">Order in the network.</p>
        <p className="max-w-xl text-sm leading-relaxed text-zinc-500">
          The unified engine for network commerce — Core, Edge, Gate, Radius,
          Ledger, and Pulse. This shell is{" "}
          <span className="text-zinc-300">Gate / Pulse / admin</span> (Next.js).
          Business logic lives in Syntropy Core (Go API).
        </p>
      </div>

      <dl className="grid gap-3 rounded-xl border border-zinc-800 bg-zinc-900/50 p-5 font-mono text-sm">
        <div className="flex justify-between gap-4">
          <dt className="text-zinc-500">API base</dt>
          <dd className="text-cyan-300">{apiBase}</dd>
        </div>
        <div className="flex justify-between gap-4">
          <dt className="text-zinc-500">Health</dt>
          <dd className="text-zinc-300">
            <a
              className="underline decoration-zinc-600 underline-offset-4 hover:text-cyan-300"
              href={`${apiBase}/healthz`}
            >
              {apiBase}/healthz
            </a>
          </dd>
        </div>
      </dl>

      <p className="text-xs text-zinc-600">
        Phase 0 shell — portal checkout and admin land in later PRs.
      </p>
    </main>
  );
}
