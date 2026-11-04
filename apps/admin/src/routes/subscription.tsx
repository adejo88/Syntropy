import { useEffect, useState } from "react";
import { authFailed, getSubscription, type OrgSubscription } from "../api/platform";
import { go } from "./nav";
import { TrialPanel } from "./lifecycle";
import { useCanWrite } from "./role";
import { formatKobo, formatWhen, message } from "./ui";

export function SubscriptionPage({
  id,
  navigate,
  onForbidden,
}: {
  id: string;
  navigate: (to: string) => void;
  onForbidden: () => void;
}) {
  const [row, setRow] = useState<OrgSubscription | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const canWrite = useCanWrite();

  useEffect(() => {
    let cancel = false;
    getSubscription(id)
      .then((sub) => {
        if (!cancel) setRow(sub);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the subscription."));
      });
    return () => {
      cancel = true;
    };
  }, [id, onForbidden, version]);

  return (
    <section>
      <a href={`/orgs/${id}`} onClick={go(navigate, `/orgs/${id}`)} className="text-sm text-primary">
        Organization
      </a>
      <h2 className="mt-2 text-lg font-semibold">Subscription</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        Non-payment is the subscription status. Abuse suspend stays on the
        organization.
      </p>
      {error ? (
        <p role="alert" className="mt-4 text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {!row && !error ? <p className="mt-6 text-sm text-muted-foreground">Loading…</p> : null}
      {row ? (
        <dl className="mt-6 space-y-3 text-sm">
          <div>
            <dt className="text-muted-foreground">Status</dt>
            <dd>{row.status}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">Billing source</dt>
            <dd>{row.billing_source}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">Trial ends</dt>
            <dd>{formatWhen(row.trial_ends_at)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">Past due until</dt>
            <dd>{formatWhen(row.past_due_until)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">Amount</dt>
            <dd>{formatKobo(row.amount_kobo)}</dd>
          </div>
        </dl>
      ) : null}
      {row && canWrite ? <TrialPanel orgID={id} status={row.status} onChanged={() => setVersion((v) => v + 1)} /> : null}
    </section>
  );
}
