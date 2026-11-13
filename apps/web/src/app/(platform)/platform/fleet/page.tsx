"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { Radio } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import {
  authFailed,
  fleetFilters,
  formatWhen,
  isFleetFilter,
  listRouters,
  message,
  parsePageParams,
  type FleetFilter,
  type FleetRouter,
  type Page,
} from "@/lib/platform-api";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

export default function PlatformFleetPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Fleet" subtitle="Routers across every organization. Read-only." onLogout={logout}>
      <FleetContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function FleetContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const rawStatus = searchParams.get("status") ?? "";
  const status: FleetFilter = isFleetFilter(rawStatus) ? rawStatus : "";
  const orgID = searchParams.get("org_id") ?? "";
  const { limit, offset } = parsePageParams(searchParams);
  const [q, setQ] = useState("");
  const [page, setPage] = useState<Page<FleetRouter> | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    listRouters(token, { status, org_id: orgID || undefined, limit, offset })
      .then((data) => {
        if (!cancel) {
          setPage(data);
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
        setError(message(err, "Could not load routers."));
      });
    return () => {
      cancel = true;
    };
  }, [token, status, orgID, limit, offset, onForbidden, tick]);

  const rows = useMemo(() => {
    const items = page?.items ?? [];
    const needle = q.trim().toLowerCase();
    if (!needle) return items;
    return items.filter((r) =>
      [r.name, r.org_name, r.site_name, r.nas_identifier, r.board_name].some((v) =>
        (v ?? "").toLowerCase().includes(needle),
      ),
    );
  }, [page, q]);

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        This view never shows credentials and cannot bootstrap, unfreeze, or send RADIUS or CoA packets.
      </p>
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
        <div className="grid gap-1.5">
          <Label htmlFor="fleet-status">Status</Label>
          <select
            id="fleet-status"
            className="flex h-9 min-w-48 rounded-md border border-input bg-background px-3 text-sm"
            value={status}
            onChange={(e) => setParams({ status: e.target.value || undefined }, { resetOffset: true })}
          >
            {fleetFilters.map((f) => (
              <option key={f.value || "all"} value={f.value}>
                {f.label}
              </option>
            ))}
          </select>
        </div>
        <div className="grid min-w-64 flex-1 gap-1.5">
          <Label htmlFor="fleet-search">Search this page</Label>
          <Input
            id="fleet-search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Router, organization, site, NAS…"
            autoComplete="off"
          />
        </div>
      </div>

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}
      {loading && !page ? <PlatformSkeletonRows /> : null}
      {!loading && page && page.total === 0 ? <PlatformEmpty>No routers match these filters.</PlatformEmpty> : null}
      {page && page.items.length > 0 ? (
        <div className="overflow-x-auto border border-border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Router</TableHead>
                <TableHead>Organization</TableHead>
                <TableHead>State</TableHead>
                <TableHead>Last seen</TableHead>
                <TableHead>RouterOS</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => (
                <TableRow key={r.id}>
                  <TableCell>
                    <Link href={`/platform/fleet/${r.id}`} className="font-medium text-primary hover:underline">
                      {r.name}
                    </Link>
                    {r.bootstrap_frozen ? (
                      <Badge variant="outline" className="ml-2">
                        frozen
                      </Badge>
                    ) : null}
                    <span className="block text-xs text-muted-foreground">{r.site_name ?? "—"}</span>
                  </TableCell>
                  <TableCell>
                    <Link href={`/platform/organizations/${r.org_id}`} className="text-primary hover:underline">
                      {r.org_name}
                    </Link>
                  </TableCell>
                  <TableCell>
                    <span className={r.online ? "text-primary" : "text-muted-foreground"}>
                      {r.online ? "online" : "offline"}
                    </span>
                    <span className="block text-xs text-muted-foreground">{r.setup_state ?? r.status ?? "—"}</span>
                  </TableCell>
                  <TableCell>{formatWhen(r.last_seen_at)}</TableCell>
                  <TableCell className="text-xs">
                    {[r.board_name, r.os_version].filter(Boolean).join(" · ") || "—"}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : null}
      {rows.length === 0 && page && page.items.length > 0 ? (
        <PlatformEmpty>No routers on this page match “{q}”.</PlatformEmpty>
      ) : null}
      {page ? (
        <PlatformPager
          total={page.total}
          limit={page.limit}
          offset={page.offset}
          disabled={loading}
          onOffset={(next) => setParams({ offset: next === 0 ? undefined : next })}
        />
      ) : null}
      {!page && !loading && !error ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <Radio className="size-4" aria-hidden />
          Sign in to load the fleet.
        </p>
      ) : null}
    </div>
  );
}
