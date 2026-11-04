import { useState } from "react";
import { getRouter, listRouters, type FleetFilter } from "../api/console";
import { useLoad } from "./load";
import { go } from "./nav";
import { fieldClass, formatWhen } from "./ui";
import { ErrorLine, Pager } from "./widgets";

const filters: Array<{ value: FleetFilter; label: string }> = [
  { value: "", label: "All" },
  { value: "online", label: "Online" },
  { value: "offline", label: "Offline" },
  { value: "offline_1h", label: "Offline over 1 hour" },
  { value: "apply_failed", label: "Apply failed" },
];

function initialFilter(): FleetFilter {
  const raw = new URLSearchParams(window.location.search).get("status") ?? "";
  return (filters.some((f) => f.value === raw) ? raw : "") as FleetFilter;
}

export function FleetPage({
  navigate,
  onForbidden,
  orgID,
}: {
  navigate: (to: string) => void;
  onForbidden: () => void;
  orgID?: string;
}) {
  const [status, setStatus] = useState<FleetFilter>(initialFilter);
  const [offset, setOffset] = useState(0);
  const { data, error } = useLoad(
    () => listRouters({ status, offset, limit: 50, org_id: orgID }),
    [status, offset, orgID],
    onForbidden,
    "Could not load routers.",
  );
  return (
    <section className="space-y-4">
      {orgID ? <h3 className="text-sm font-medium">Routers</h3> : <h2 className="text-lg font-semibold">Fleet</h2>}
      <label className="block max-w-xs text-sm">
        <span className="text-muted-foreground">Show</span>
        <select
          className={fieldClass}
          value={status}
          onChange={(e) => {
            setStatus(e.target.value as FleetFilter);
            setOffset(0);
          }}
        >
          {filters.map((f) => (
            <option key={f.value} value={f.value}>
              {f.label}
            </option>
          ))}
        </select>
      </label>
      <ErrorLine error={error} />
      {!data && !error ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {data && data.items.length === 0 ? <p className="text-sm text-muted-foreground">No routers match.</p> : null}
      {data && data.items.length > 0 ? (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                <th className="py-2 pr-3">Router</th>
                {orgID ? null : <th className="py-2 pr-3">Organization</th>}
                <th className="py-2 pr-3">State</th>
                <th className="py-2 pr-3">Last seen</th>
                <th className="py-2 pr-3">RouterOS</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {data.items.map((r) => (
                <tr key={r.id}>
                  <td className="py-2 pr-3">
                    <a href={`/routers/${r.id}`} onClick={go(navigate, `/routers/${r.id}`)} className="text-primary">
                      {r.name}
                    </a>
                    {r.bootstrap_frozen ? <span className="ml-2 rounded bg-muted px-1 text-xs">frozen</span> : null}
                    <span className="block text-xs text-muted-foreground">{r.site_name ?? ""}</span>
                  </td>
                  {orgID ? null : (
                    <td className="py-2 pr-3">
                      <a href={`/orgs/${r.org_id}`} onClick={go(navigate, `/orgs/${r.org_id}`)} className="text-primary">
                        {r.org_name}
                      </a>
                    </td>
                  )}
                  <td className="py-2 pr-3">
                    <span className={r.online ? "text-primary" : "text-muted-foreground"}>{r.online ? "online" : "offline"}</span>
                    <span className="block text-xs text-muted-foreground">{r.setup_state ?? r.status ?? ""}</span>
                  </td>
                  <td className="py-2 pr-3">{formatWhen(r.last_seen_at)}</td>
                  <td className="py-2 pr-3 text-xs">{[r.board_name, r.os_version].filter(Boolean).join(" · ") || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
      {data ? <Pager total={data.total} limit={data.limit} offset={data.offset} onOffset={setOffset} /> : null}
    </section>
  );
}

const detailFields: Array<[string, string]> = [
  ["site_name", "Site"],
  ["nas_identifier", "NAS identifier"],
  ["wg_address", "WireGuard address"],
  ["status", "Status"],
  ["setup_state", "Setup state"],
  ["provision_stage", "Provision stage"],
  ["stage_detail", "Stage detail"],
  ["last_handshake_at", "Last handshake"],
  ["telemetry_at", "Last telemetry"],
  ["cpu_load_pct", "CPU %"],
  ["memory_used_pct", "Memory %"],
  ["uptime_sec", "Uptime (s)"],
  ["board_name", "Board"],
  ["os_version", "RouterOS"],
  ["firmware", "Firmware"],
  ["enforcement_mode", "Enforcement"],
  ["bootstrap_mode", "Bootstrap mode"],
  ["setup_completed_at", "Setup completed"],
  ["created_at", "Created"],
];

function show(key: string, value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  if (key.endsWith("_at") && typeof value === "string") return formatWhen(value);
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

export function RouterPage({ id, navigate, onForbidden }: { id: string; navigate: (to: string) => void; onForbidden: () => void }) {
  const { data, error } = useLoad(() => getRouter(id), [id], onForbidden, "Could not load the router.");
  return (
    <section className="space-y-4">
      <a href="/fleet" onClick={go(navigate, "/fleet")} className="text-sm text-primary">
        Fleet
      </a>
      <h2 className="text-lg font-semibold">{data?.name ?? "Router"}</h2>
      <ErrorLine error={error} />
      {data ? (
        <>
          <p className="text-sm text-muted-foreground">
            Read-only. Organization{" "}
            <a href={`/orgs/${data.org_id}`} onClick={go(navigate, `/orgs/${data.org_id}`)} className="text-primary">
              {data.org_name}
            </a>
            . Credentials are never shown here.
          </p>
          {data.bootstrap_frozen ? (
            <p className="rounded-md border border-border bg-muted p-3 text-sm">
              Bootstrap is frozen for this router. The console cannot re-bootstrap or unfreeze it.
            </p>
          ) : null}
          <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm md:grid-cols-2">
            {detailFields.map(([key, label]) => (
              <div key={key} className="flex justify-between gap-3 border-b border-border py-1">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="text-right">{show(key, data[key])}</dd>
              </div>
            ))}
          </dl>
          {data.last_apply_report ? (
            <details className="text-sm">
              <summary className="cursor-pointer text-primary">Last apply report</summary>
              <pre className="mt-2 overflow-x-auto rounded bg-muted p-3 text-xs">{JSON.stringify(data.last_apply_report, null, 2)}</pre>
            </details>
          ) : null}
        </>
      ) : null}
    </section>
  );
}
