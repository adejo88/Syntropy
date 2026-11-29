"use client";

import { useEffect, useState } from "react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformPager } from "@/components/platform/platform-pager";
import { PlatformEmpty, PlatformError, PlatformSkeletonRows } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  authFailed,
  formatWhen,
  listEmails,
  message,
  parsePageParams,
  type EmailList,
} from "@/lib/platform-api";
import { Mail } from "lucide-react";

const statuses = [
  { value: "", label: "All" },
  { value: "queued", label: "Queued" },
  { value: "sending", label: "Sending" },
  { value: "sent", label: "Sent" },
  { value: "failed", label: "Failed" },
];

export default function PlatformEmailsPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Emails" subtitle="Outbound Resend delivery log" onLogout={logout}>
      <EmailsContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function EmailsContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const status = searchParams.get("status") ?? "";
  const { limit, offset } = parsePageParams(searchParams);
  const [page, setPage] = useState<EmailList | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    listEmails(token, { status: status || undefined, limit, offset })
      .then((data) => {
        if (cancel) return;
        setPage(data);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load emails."));
      });
    return () => {
      cancel = true;
    };
  }, [token, status, limit, offset, onForbidden, tick]);

  return (
    <div className="space-y-4">
      {page && !page.email_enabled ? (
        <Alert>
          <Mail className="size-4" />
          <AlertTitle>Email is disabled</AlertTitle>
          <AlertDescription>
            RESEND_API_KEY or SYNTROPY_EMAIL_FROM is not set on this deployment. Invite and reset
            links are shown once in the console instead of being sent. Message bodies are never
            stored in this log.
          </AlertDescription>
        </Alert>
      ) : null}
      {page?.email_enabled ? (
        <p className="text-sm text-muted-foreground">
          Mail is sent through Resend from the worker. Failed rows keep the last error; the API does
          not offer a resend action, so a new invite or reset must be issued.
        </p>
      ) : null}

      <div className="grid max-w-xs gap-1.5">
        <Label htmlFor="email-status">Status</Label>
        <select
          id="email-status"
          className="flex h-9 rounded-md border border-input bg-background px-3 text-sm"
          value={status}
          onChange={(e) => setParams({ status: e.target.value || undefined }, { resetOffset: true })}
        >
          {statuses.map((s) => (
            <option key={s.value || "all"} value={s.value}>
              {s.label}
            </option>
          ))}
        </select>
      </div>

      {error ? <PlatformError message={error} onRetry={() => setTick((n) => n + 1)} /> : null}
      {loading && !page ? <PlatformSkeletonRows /> : null}
      {page && page.items.length === 0 ? <PlatformEmpty>No emails match this status.</PlatformEmpty> : null}
      {page && page.items.length > 0 ? (
        <div className="overflow-x-auto border border-border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>To</TableHead>
                <TableHead>Kind</TableHead>
                <TableHead>Subject</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Created</TableHead>
                <TableHead>Sent</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {page.items.map((row) => (
                <TableRow key={row.id}>
                  <TableCell className="font-medium">{row.to_email}</TableCell>
                  <TableCell className="text-xs">{row.kind}</TableCell>
                  <TableCell>{row.subject}</TableCell>
                  <TableCell>
                    <Badge variant={row.status === "failed" ? "destructive" : row.status === "sent" ? "default" : "outline"}>
                      {row.status}
                    </Badge>
                    {row.attempts > 1 ? (
                      <span className="ml-2 text-xs text-muted-foreground">{row.attempts} attempts</span>
                    ) : null}
                    {row.last_error ? (
                      <span className="mt-1 block text-xs text-destructive">{row.last_error}</span>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-xs">{formatWhen(row.created_at)}</TableCell>
                  <TableCell className="text-xs">{formatWhen(row.sent_at)}</TableCell>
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
