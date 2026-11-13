"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  authFailed,
  formatWhen,
  getRouter,
  message,
  type RouterDetail,
} from "@/lib/platform-api";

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

const hidden = new Set([
  "router_admin_password",
  "telemetry_token",
  "wg_private_key",
  "wg_preshared_key",
  "password",
  "secret",
  "token",
]);

function show(key: string, value: unknown): string {
  if (hidden.has(key) || /password|secret|token|private_key/i.test(key)) return "—";
  if (value === null || value === undefined || value === "") return "—";
  if (key.endsWith("_at") && typeof value === "string") return formatWhen(value);
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

export default function PlatformRouterPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Router" subtitle="Read-only fleet detail" onLogout={logout}>
      <RouterContent id={id} token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function RouterContent({ id, token, onForbidden }: { id: string; token: string; onForbidden: () => void }) {
  const [data, setData] = useState<RouterDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    getRouter(id, token)
      .then((row) => {
        if (!cancel) {
          setData(row);
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the router."));
      });
    return () => {
      cancel = true;
    };
  }, [id, token, onForbidden]);

  return (
    <div className="space-y-4">
      <Link href="/platform/fleet" className="inline-flex items-center gap-1 text-sm text-primary hover:underline">
        <ArrowLeft className="size-4" aria-hidden />
        Fleet
      </Link>
      <h2 className="text-lg font-semibold">{data?.name ?? "Router"}</h2>
      {loading ? <PlatformLoading label="Loading router…" /> : null}
      {error ? <PlatformError message={error} /> : null}
      {data ? (
        <>
          <p className="text-sm text-muted-foreground">
            Read-only. Organization{" "}
            <Link href={`/platform/organizations/${data.org_id}`} className="text-primary hover:underline">
              {data.org_name}
            </Link>
            . Credentials are never shown here.
          </p>
          {data.bootstrap_frozen ? (
            <Alert>
              <AlertTitle>Bootstrap is frozen</AlertTitle>
              <AlertDescription>
                The console cannot re-bootstrap or unfreeze this router.
              </AlertDescription>
            </Alert>
          ) : null}
          <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm md:grid-cols-2">
            {detailFields.map(([key, label]) => (
              <div key={key} className="flex justify-between gap-3 border-b border-border py-1">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="text-right font-mono text-xs">{show(key, data[key])}</dd>
              </div>
            ))}
          </dl>
          {data.last_apply_report ? (
            <details className="text-sm">
              <summary className="cursor-pointer text-primary">Last apply report</summary>
              <pre className="mt-2 overflow-x-auto rounded bg-muted p-3 text-xs">
                {JSON.stringify(data.last_apply_report, null, 2)}
              </pre>
            </details>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
