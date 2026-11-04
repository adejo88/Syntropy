import { getHealth, type Health } from "../api/console";
import { useLoad } from "./load";
import { formatWhen, quietButton } from "./ui";
import { ErrorLine } from "./widgets";

const expected = ["api", "worker", "outbox", "radius", "wireguard"];

function detailText(detail: Record<string, unknown>): string {
  return Object.entries(detail)
    .map(([k, v]) => `${k.replace(/_/g, " ")}: ${v == null ? "—" : typeof v === "string" && /^\d{4}-\d\d-\d\dT/.test(v) ? formatWhen(v) : String(v)}`)
    .join(" · ");
}

// FR-52: last reported status. A component silent for 2× its interval is stale.
export function HealthPage({ onForbidden }: { onForbidden: () => void }) {
  const { data, error, reload } = useLoad<Health>(getHealth, [], onForbidden, "Could not load health.");
  const rows = data ? expected.map((name) => data.components.find((c) => c.component === name) ?? null) : [];
  return (
    <section>
      <h2 className="text-lg font-semibold">System health</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        Reported by each component. This page never contacts RADIUS, routers or the tunnel.
      </p>
      <button type="button" className={`mt-3 ${quietButton}`} onClick={reload}>
        Refresh
      </button>
      <ErrorLine error={error} />
      {data ? (
        <table className="mt-6 w-full text-left text-sm">
          <thead className="text-muted-foreground">
            <tr className="border-b border-border">
              <th className="py-2 pr-4 font-medium">Component</th>
              <th className="py-2 pr-4 font-medium">Status</th>
              <th className="py-2 pr-4 font-medium">Last report</th>
              <th className="py-2 font-medium">Detail</th>
            </tr>
          </thead>
          <tbody>
            <tr className="border-b border-border">
              <td className="py-2 pr-4">database</td>
              <td className="py-2 pr-4">{data.db.status}</td>
              <td className="py-2 pr-4">{formatWhen(data.checked_at)}</td>
              <td className="py-2">migration {data.db.migration_version ?? "—"}{data.db.migration_dirty ? " (dirty)" : ""}</td>
            </tr>
            {rows.map((c, i) => (
              <tr key={expected[i]} className="border-b border-border">
                <td className="py-2 pr-4">{expected[i]}</td>
                <td className={`py-2 pr-4 ${!c || c.status !== "ok" ? "text-destructive" : ""}`}>{c ? c.status : "never reported"}</td>
                <td className="py-2 pr-4">{formatWhen(c?.reported_at)}</td>
                <td className="py-2">{c ? detailText(c.detail) : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </section>
  );
}
