"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  authFailed,
  formatWhen,
  listAudit,
  message,
  parsePageParams,
  toISOFromLocal,
  verifyAuditChain,
  type AuditChain,
  type AuditRow,
  type Page,
} from "@/lib/platform-api";

export default function PlatformAuditPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Audit log" subtitle="Append-only, hash-chained history of platform actions" onLogout={logout}>
      <AuditContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function AuditContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const { limit, offset } = parsePageParams(searchParams);
  const action = searchParams.get("action") ?? "";
  const actor = searchParams.get("actor") ?? "";
  const orgID = searchParams.get("org_id") ?? "";
  const from = searchParams.get("from") ?? "";
  const to = searchParams.get("to") ?? "";
  const [page, setPage] = useState<Page<AuditRow> | null>(null);
  const [chain, setChain] = useState<AuditChain | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const [open, setOpen] = useState<string | null>(null);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    Promise.all([
      listAudit(
        {
          action: action || undefined,
          actor: actor || undefined,
          org_id: orgID || undefined,
          from: from || undefined,
          to: to || undefined,
          limit,
          offset,
        },
        token,
      ),
      verifyAuditChain(token).catch(() => null),
    ])
      .then(([data, verified]) => {
        if (cancel) return;
        setPage(data);
        if (verified) setChain(verified);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load the audit log."));
      });
    return () => {
      cancel = true;
    };
  }, [token, action, actor, orgID, from, to, limit, offset, onForbidden, tick]);

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const text = (key: string) => String(form.get(key) ?? "").trim();
    setParams(
      {
        action: text("action") || undefined,
        actor: text("actor") || undefined,
        org_id: text("org_id") || undefined,
        from: toISOFromLocal(String(form.get("from") ?? "")),
        to: toISOFromLocal(String(form.get("to") ?? "")),
      },
      { resetOffset: true },
    );
  }

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Read-only. Entries cannot be edited or deleted from the console.
      </p>
      {chain ? (
        <p className="text-sm" role="status">
          Chain verification:{" "}
          {chain.ok ? (
            <Badge>Intact ({chain.total} rows)</Badge>
          ) : (
            <Badge variant="destructive">
              Broken ({chain.broken} of {chain.total})
              {chain.first_broken ? ` · first ${chain.first_broken}` : ""}
            </Badge>
          )}
        </p>
      ) : null}

      <form className="grid grid-cols-1 gap-3 md:grid-cols-6" onSubmit={onSubmit}>
        <div className="grid gap-1.5 md:col-span-2">
          <Label htmlFor="audit-action">Action starts with</Label>
          <Input id="audit-action" name="action" defaultValue={action} placeholder="platform." autoComplete="off" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="audit-actor">Actor user id</Label>
          <Input id="audit-actor" name="actor" defaultValue={actor} autoComplete="off" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="audit-org">Organization id</Label>
          <Input id="audit-org" name="org_id" defaultValue={orgID} autoComplete="off" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="audit-from">From</Label>
          <Input id="audit-from" name="from" type="datetime-local" defaultValue={from ? from.slice(0, 16) : ""} />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="audit-to">To</Label>
          <Input id="audit-to" name="to" type="datetime-local" defaultValue={to ? to.slice(0, 16) : ""} />
        </div>
        <div className="flex items-end gap-2 md:col-span-6">
          <Button type="submit">Apply filters</Button>
          <Button type="button" variant="outline" onClick={() => setParams({ action: undefined, actor: undefined, org_id: undefined, from: undefined, to: undefined }, { resetOffset: true })}>
            Clear
          </Button>
        </div>
      </form>

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}
      {loading && !page ? <PlatformSkeletonRows /> : null}
      {page && page.items.length === 0 ? <PlatformEmpty>No audit entries match these filters.</PlatformEmpty> : null}
      {page && page.items.length > 0 ? (
        <ul className="divide-y divide-border border border-border">
          {page.items.map((row) => (
            <li key={row.id} className="px-4 py-3 text-sm">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <p className="font-medium">
                  {row.action}
                  {row.outcome ? (
                    <Badge variant="outline" className="ml-2 font-normal">
                      {row.outcome}
                    </Badge>
                  ) : null}
                </p>
                <time className="text-xs text-muted-foreground" dateTime={row.created_at}>
                  {formatWhen(row.created_at)}
                </time>
              </div>
              <p className="text-xs text-muted-foreground">
                {row.actor_email ?? row.actor_type ?? "system"}
                {row.org_id ? (
                  <>
                    {" · "}
                    <Link href={`/platform/organizations/${row.org_id}`} className="text-primary hover:underline">
                      {row.org_name ?? row.org_id}
                    </Link>
                  </>
                ) : null}
                {row.entity_type ? ` · ${row.entity_type}` : ""}
              </p>
              {row.metadata && JSON.stringify(row.metadata) !== "{}" ? (
                <div className="mt-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="h-auto px-0 text-xs text-primary"
                    aria-expanded={open === row.id}
                    onClick={() => setOpen(open === row.id ? null : row.id)}
                  >
                    {open === row.id ? "Hide details" : "Details"}
                  </Button>
                  {open === row.id ? (
                    <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 text-xs">
                      {JSON.stringify(row.metadata, null, 2)}
                    </pre>
                  ) : null}
                </div>
              ) : null}
            </li>
          ))}
        </ul>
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
    </div>
  );
}
