"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { MailWarning } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import {
  authFailed,
  formatWhen,
  getRegistrationCounts,
  isRegistrationStatus,
  listRegistrations,
  message,
  parsePageParams,
  registrationStatuses,
  registrationStatusLabel,
  type RegistrationCounts,
  type RegistrationList,
} from "@/lib/platform-api";
import { businessTypeLabel, routersLabel, statusVariant } from "@/lib/registration-labels";

export default function PlatformRegistrationsPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Registrations" subtitle="Companies applying to join Syntropy" onLogout={logout}>
      <RegistrationsContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function RegistrationsContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const rawStatus = searchParams.get("status");
  // No param = the review queue; "all" = every status.
  const status =
    rawStatus === null ? "pending_review" : rawStatus === "all" ? "" : isRegistrationStatus(rawStatus) ? rawStatus : "pending_review";
  const q = searchParams.get("q") ?? "";
  const { limit, offset } = parsePageParams(searchParams, { limit: 25 });
  const [page, setPage] = useState<RegistrationList | null>(null);
  const [counts, setCounts] = useState<RegistrationCounts | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const [search, setSearch] = useState(q);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch-on-mount, same pattern as other platform pages
    setLoading(true);
    Promise.all([
      listRegistrations(token, { status: status || "", q: q || undefined, limit, offset }),
      getRegistrationCounts(token),
    ])
      .then(([data, c]) => {
        if (cancel) return;
        setPage(data);
        setCounts(c);
        setError(null);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load registrations."));
      });
    return () => {
      cancel = true;
    };
  }, [token, status, q, limit, offset, onForbidden, tick]);

  function onSearch(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setParams({ q: search.trim() || undefined }, { resetOffset: true });
  }

  return (
    <div className="space-y-4">
      {page && !page.email_enabled ? (
        <Alert>
          <MailWarning className="size-4" />
          <AlertTitle>Email is off on this deployment</AlertTitle>
          <AlertDescription>
            Applicants can&apos;t confirm their email, so new applications arrive here unconfirmed. Approving one
            gives you a one-time set-password link to send to the applicant yourself.
          </AlertDescription>
        </Alert>
      ) : null}

      <nav aria-label="Filter by status" className="flex flex-wrap gap-2">
        {registrationStatuses.map((s) => {
          const active = s.value === status;
          const n = s.value && counts ? counts[s.value] : null;
          return (
            <Button
              key={s.value || "all"}
              type="button"
              size="sm"
              variant={active ? "default" : "outline"}
              aria-pressed={active}
              onClick={() =>
                setParams({ status: s.value === "pending_review" ? undefined : s.value || "all" }, { resetOffset: true })
              }
            >
              {s.label}
              {n !== null && n !== undefined ? <span className="ml-1 font-mono text-xs opacity-80">({n})</span> : null}
            </Button>
          );
        })}
      </nav>

      <form onSubmit={onSearch} className="flex max-w-md items-end gap-2" role="search">
        <div className="grid flex-1 gap-1.5">
          <Label htmlFor="reg-search">Search company, contact or email</Label>
          <Input id="reg-search" value={search} onChange={(e) => setSearch(e.target.value)} />
        </div>
        <Button type="submit" variant="outline">
          Search
        </Button>
      </form>

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}
      {loading && !page ? <PlatformSkeletonRows /> : null}
      {page && page.items.length === 0 ? (
        <PlatformEmpty>
          {status === "pending_review" ? "Nothing waiting for review." : "No applications match this filter."}
        </PlatformEmpty>
      ) : null}
      {page && page.items.length > 0 ? (
        <div className="overflow-x-auto border border-border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Company</TableHead>
                <TableHead>Contact</TableHead>
                <TableHead>Location</TableHead>
                <TableHead>Size</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Applied</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {page.items.map((row) => (
                <TableRow key={row.id}>
                  <TableCell>
                    <Link href={`/platform/registrations/${row.id}`} className="font-medium text-primary hover:underline">
                      {row.company_name}
                    </Link>
                    <span className="block text-xs text-muted-foreground">{businessTypeLabel(row.business_type)}</span>
                  </TableCell>
                  <TableCell>
                    {row.contact_name}
                    <span className="block text-xs text-muted-foreground">{row.email}</span>
                  </TableCell>
                  <TableCell className="text-sm">
                    {row.city}, {row.state}
                  </TableCell>
                  <TableCell className="text-xs">{routersLabel(row.expected_routers)}</TableCell>
                  <TableCell>
                    <Badge variant={statusVariant(row.status)}>{registrationStatusLabel(row.status)}</Badge>
                    {!row.email_verified && row.status === "pending_review" ? (
                      <span className="mt-1 block text-xs text-amber-600 dark:text-amber-400">Email not confirmed</span>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-xs">{formatWhen(row.created_at)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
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
