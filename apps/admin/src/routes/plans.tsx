import { useEffect, useState } from "react";
import { authFailed, listPlans, type PlanRow } from "../api/platform";
import { formatKobo, message } from "./ui";

export function PlansPage({ onForbidden }: { onForbidden: () => void }) {
  const [plans, setPlans] = useState<PlanRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancel = false;
    listPlans()
      .then((rows) => {
        if (!cancel) setPlans(rows);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load plans."));
        setPlans([]);
      });
    return () => {
      cancel = true;
    };
  }, [onForbidden]);

  return (
    <section>
      <h2 className="text-lg font-semibold">Plans</h2>
      <p className="mt-1 text-sm text-muted-foreground">The monthly plan is read-only.</p>
      {error ? (
        <p role="alert" className="mt-4 text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {plans === null ? <p className="mt-6 text-sm text-muted-foreground">Loading…</p> : null}
      {plans && plans.length === 0 && !error ? (
        <p className="mt-6 text-sm text-muted-foreground">No monthly plan is stored.</p>
      ) : null}
      {plans && plans.length > 0 ? (
        <ul className="mt-6 space-y-4">
          {plans.map((plan) => (
            <li key={plan.id} className="rounded-md border border-border bg-card p-4 text-sm">
              <p className="font-medium">{plan.code}</p>
              <p className="mt-1 text-muted-foreground">
                {plan.interval} · {formatKobo(plan.amount_kobo)} · {plan.currency}
              </p>
              <p className="mt-1 text-muted-foreground">
                {plan.max_sites} sites · {plan.max_routers} routers
                {plan.active ? "" : " · inactive"}
              </p>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
