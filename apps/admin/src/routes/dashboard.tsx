import { getStats } from "../api/console";
import { useLoad } from "./load";
import { go } from "./nav";
import { formatWhen } from "./ui";
import { ErrorLine, Stat } from "./widgets";

function count(map: Record<string, number> | undefined, key: string): number {
  return map?.[key] ?? 0;
}

export function DashboardPage({ navigate, onForbidden }: { navigate: (to: string) => void; onForbidden: () => void }) {
  const { data, error } = useLoad(getStats, [], onForbidden, "Could not load platform stats.");
  return (
    <section className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold">Platform overview</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Counts across every organization. {data ? `As of ${formatWhen(data.computed_at)}.` : ""}
        </p>
      </div>
      <ErrorLine error={error} />
      {!data && !error ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {data ? (
        <>
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
            <Stat label="Active organizations" value={count(data.orgs_by_status, "active")} href="/orgs" onClick={go(navigate, "/orgs")} />
            <Stat label="Suspended" value={count(data.orgs_by_status, "suspended")} />
            <Stat label="Deleted" value={count(data.orgs_by_status, "deleted")} />
            <Stat label="Trialing" value={count(data.subscriptions_by_status, "trialing")} />
            <Stat label="Paying" value={count(data.subscriptions_by_status, "active")} />
            <Stat label="Past due" value={count(data.subscriptions_by_status, "past_due")} />
            <Stat label="Routers online" value={`${data.routers_online} / ${data.routers_total}`} href="/fleet" onClick={go(navigate, "/fleet")} />
            <Stat label="Apply failed" value={data.routers_apply_failed} href="/fleet?status=apply_failed" onClick={go(navigate, "/fleet?status=apply_failed")} />
            <Stat label="Vouchers sold, 24 h" value={data.vouchers_sold_24h} />
            <Stat label="Vouchers sold, 30 d" value={data.vouchers_sold_30d} />
            <Stat label="Active sessions" value={data.active_sessions} />
          </div>
        </>
      ) : null}
    </section>
  );
}
