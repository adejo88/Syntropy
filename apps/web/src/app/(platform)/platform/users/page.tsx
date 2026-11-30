"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformEmpty, PlatformError } from "@/components/platform/platform-states";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  authFailed,
  formatWhen,
  issuePasswordReset,
  lockUser,
  message,
  revokeUserSessions,
  searchUsers,
  unlockUser,
  type PlatformUserRow,
  type ResetResult,
} from "@/lib/platform-api";
import { lockReasonSchema as reasonSchema } from "@/lib/platform-forms";

export default function PlatformUsersPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Users" subtitle="Search accounts across every organization" onLogout={logout}>
      <UsersContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function UsersContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const initial = searchParams.get("q") ?? "";
  const [q, setQ] = useState(initial);
  const [rows, setRows] = useState<PlatformUserRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [lastQ, setLastQ] = useState(initial);
  const { canWrite } = usePlatformRole();

  async function run(query: string) {
    const needle = query.trim();
    setLastQ(needle);
    setParams({ q: needle || undefined });
    if (!needle) {
      setRows(null);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      setRows(await searchUsers(needle, token));
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not search users."));
    } finally {
      setBusy(false);
    }
  }

  function onSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void run(q);
  }

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Search by email or name prefix, or paste a user id. Searches are audited by hash, not cleartext.
        Password reset links cannot be issued for platform administrators.
      </p>
      <form className="flex flex-wrap items-end gap-3" onSubmit={onSearch}>
        <div className="grid min-w-72 flex-1 gap-1.5">
          <Label htmlFor="user-q">Search</Label>
          <Input
            id="user-q"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            autoComplete="off"
            placeholder="email, name, or user id"
          />
        </div>
        <Button type="submit" disabled={busy || !q.trim()}>
          {busy ? "Searching…" : "Search"}
        </Button>
      </form>
      {error ? <PlatformError message={error} onRetry={() => void run(lastQ)} /> : null}
      {rows && rows.length === 0 ? <PlatformEmpty>No users match.</PlatformEmpty> : null}
      {rows && rows.length > 0 ? (
        <ul className="divide-y divide-border border border-border">
          {rows.map((u) => (
            <li key={u.id} className="space-y-2 px-4 py-3 text-sm">
              <p>
                <span className="font-medium">{u.email}</span>
                {u.display_name ? <span className="text-muted-foreground"> · {u.display_name}</span> : null}
                <Badge variant="outline" className="ml-2">
                  {u.status}
                </Badge>
                {u.is_platform_admin ? (
                  <Badge className="ml-2">{u.platform_role ?? "admin"}</Badge>
                ) : null}
              </p>
              <p className="font-mono text-xs text-muted-foreground">{u.id}</p>
              <p className="text-xs text-muted-foreground">Last sign-in {formatWhen(u.last_login_at)}</p>
              <ul className="text-xs">
                {u.memberships.map((m) => (
                  <li key={m.org_id}>
                    <Link href={`/platform/organizations/${m.org_id}`} className="text-primary hover:underline">
                      {m.org_name}
                    </Link>{" "}
                    · {m.role} · {m.status}
                  </li>
                ))}
              </ul>
              {canWrite ? (
                <UserActions
                  user={u}
                  token={token}
                  onForbidden={onForbidden}
                  onChanged={() => void run(lastQ)}
                />
              ) : (
                <p className="text-xs text-muted-foreground">Support can view accounts but cannot lock, reset, or revoke sessions.</p>
              )}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

function UserActions({
  user,
  token,
  onForbidden,
  onChanged,
}: {
  user: PlatformUserRow;
  token: string;
  onForbidden: () => void;
  onChanged: () => void;
}) {
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [reset, setReset] = useState<ResetResult | null>(null);
  const reasonOk = reasonSchema.safeParse(reason).success;

  async function run(fn: () => Promise<unknown>, done: string) {
    setBusy(true);
    setNote(null);
    try {
      await fn();
      setNote(done);
      onChanged();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setNote(message(err, "That did not work."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-2 text-xs">
      <div className="flex flex-wrap items-end gap-2">
        <div className="grid gap-1">
          <Label htmlFor={`reason-${user.id}`}>Reason (lock or unlock)</Label>
          <Input
            id={`reason-${user.id}`}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className="h-8"
          />
        </div>
        {user.status === "active" ? (
          <Button
            type="button"
            variant="destructive"
            size="sm"
            disabled={busy || !reasonOk}
            onClick={() => void run(() => lockUser(user.id, reason.trim(), token), "Locked. Sessions revoked.")}
          >
            Lock
          </Button>
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy || !reasonOk}
            onClick={() => void run(() => unlockUser(user.id, reason.trim(), token), "Unlocked.")}
          >
            Unlock
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={() => void run(() => revokeUserSessions(user.id, token), "All sessions revoked.")}
        >
          Revoke sessions
        </Button>
        {user.is_platform_admin ? (
          <span className="text-muted-foreground">Reset links cannot be issued for platform administrators.</span>
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy || user.status !== "active"}
            onClick={() =>
              void run(async () => setReset(await issuePasswordReset(user.id, token)), "Reset issued. The current password works until the link is used.")
            }
          >
            Reset link
          </Button>
        )}
      </div>
      {reset?.delivery === "console_link" && reset.reset_url ? (
        <Alert>
          <AlertDescription>
            <p>Send this link to the user now. It works once and is not shown again.</p>
            <Input readOnly value={reset.reset_url} className="mt-2 font-mono text-xs" onFocus={(e) => e.target.select()} />
          </AlertDescription>
        </Alert>
      ) : null}
      {reset?.delivery === "email" ? <p>The reset link was emailed to the user.</p> : null}
      {note ? (
        <p role="status" className="text-muted-foreground">
          {note}
        </p>
      ) : null}
    </div>
  );
}
