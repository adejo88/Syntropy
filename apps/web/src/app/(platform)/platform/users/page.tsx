"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import Link from "next/link";
import { KeyRound, Lock, MoreHorizontal, ShieldOff, Unlock } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { usePlatformSearch } from "@/components/platform/use-platform-search";
import { PlatformError } from "@/components/platform/platform-states";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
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
    <PlatformShell title="Users" subtitle="Find an account, then lock, reset, or sign it out" onLogout={logout}>
      <UsersContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function initials(user: PlatformUserRow) {
  const source = (user.display_name?.trim() || user.email).split(/[\s@._-]+/).filter(Boolean);
  return ((source[0]?.[0] ?? "?") + (source[1]?.[0] ?? "")).toUpperCase();
}

function statusVariant(status: string): "default" | "secondary" | "destructive" {
  const value = status.toLowerCase();
  if (value === "active") return "default";
  if (value === "locked" || value === "suspended" || value === "disabled") return "destructive";
  return "secondary";
}

function UsersContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { searchParams, setParams } = usePlatformSearch();
  const initial = searchParams.get("q") ?? "";
  const [q, setQ] = useState(initial);
  const [rows, setRows] = useState<PlatformUserRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [lastQ, setLastQ] = useState(initial);
  const started = useRef(false);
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

  useEffect(() => {
    if (started.current || !token || !initial.trim()) return;
    started.current = true;
    void run(initial);
    // Restore a shared search link once. Later edits go through the form.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, initial]);

  function onSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void run(q);
  }

  return (
    <Card size="sm">
      <CardHeader className="border-b">
        <CardTitle className="normal-case tracking-tight">Directory</CardTitle>
        <CardDescription>
          Search by email or name prefix, or paste a user id. Searches are audited by hash, not cleartext.
          {canWrite
            ? " Password reset links cannot be issued for platform administrators."
            : " This sign-in can read accounts. Lock, reset, and session revoke need a superadmin."}
        </CardDescription>
      </CardHeader>
      <CardContent className="border-b">
        <form className="flex flex-col gap-3 sm:flex-row sm:items-end" onSubmit={onSearch}>
          <div className="grid min-w-0 flex-1 gap-1.5">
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
      </CardContent>
      {error ? (
        <div className="px-(--card-spacing) py-4">
          <PlatformError message={error} onRetry={() => void run(lastQ)} />
        </div>
      ) : null}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>User</TableHead>
            <TableHead>Status</TableHead>
            <TableHead>Organizations</TableHead>
            <TableHead>Last sign-in</TableHead>
            {canWrite ? <TableHead className="text-right">Actions</TableHead> : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows === null ? (
            <TableRow>
              <TableCell colSpan={canWrite ? 5 : 4} className="py-10 text-center text-muted-foreground whitespace-normal">
                Search to find an account.
              </TableCell>
            </TableRow>
          ) : rows.length === 0 ? (
            <TableRow>
              <TableCell colSpan={canWrite ? 5 : 4} className="py-10 text-center text-muted-foreground whitespace-normal">
                No users match.
              </TableCell>
            </TableRow>
          ) : (
            rows.map((user) => (
              <TableRow key={user.id}>
                <TableCell className="whitespace-normal">
                  <div className="flex items-center gap-3">
                    <Avatar size="sm">
                      <AvatarFallback>{initials(user)}</AvatarFallback>
                    </Avatar>
                    <div className="min-w-0">
                      <p className="truncate font-medium">{user.display_name || user.email}</p>
                      <p className="truncate text-xs text-muted-foreground">{user.email}</p>
                      {user.is_platform_admin ? (
                        <Badge variant="secondary" className="mt-1">
                          {user.platform_role ?? "admin"}
                        </Badge>
                      ) : null}
                    </div>
                  </div>
                </TableCell>
                <TableCell>
                  <Badge variant={statusVariant(user.status)}>{user.status}</Badge>
                </TableCell>
                <TableCell className="whitespace-normal">
                  {user.memberships.length === 0 ? (
                    <span className="text-muted-foreground">No organization</span>
                  ) : (
                    <ul className="space-y-1">
                      {user.memberships.slice(0, 3).map((m) => (
                        <li key={m.org_id}>
                          <Link href={`/platform/organizations/${m.org_id}`} className="text-primary hover:underline">
                            {m.org_name}
                          </Link>
                          <span className="text-muted-foreground"> · {m.role} · {m.status}</span>
                        </li>
                      ))}
                      {user.memberships.length > 3 ? (
                        <li className="text-xs text-muted-foreground">{user.memberships.length - 3} more</li>
                      ) : null}
                    </ul>
                  )}
                </TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{formatWhen(user.last_login_at)}</TableCell>
                {canWrite ? (
                  <TableCell className="text-right">
                    <UserActions
                      user={user}
                      token={token}
                      onForbidden={onForbidden}
                      onChanged={() => void run(lastQ)}
                    />
                  </TableCell>
                ) : null}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
    </Card>
  );
}

type PendingAction = "lock" | "unlock" | "revoke" | "reset";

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
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [reset, setReset] = useState<ResetResult | null>(null);
  const needsReason = pending === "lock" || pending === "unlock";
  const reasonOk = reasonSchema.safeParse(reason).success;

  function close() {
    if (busy) return;
    setPending(null);
    setReason("");
  }

  async function confirm() {
    if (!pending) return;
    if (needsReason && !reasonOk) return;
    setBusy(true);
    setNote(null);
    try {
      if (pending === "lock") {
        await lockUser(user.id, reason.trim(), token);
        setNote("Locked. Sessions revoked.");
      } else if (pending === "unlock") {
        await unlockUser(user.id, reason.trim(), token);
        setNote("Unlocked.");
      } else if (pending === "revoke") {
        await revokeUserSessions(user.id, token);
        setNote("All sessions revoked.");
      } else {
        setReset(await issuePasswordReset(user.id, token));
        setNote("Reset issued. The current password works until the link is used.");
      }
      setPending(null);
      setReason("");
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

  const copy =
    pending === "lock"
      ? {
          title: "Lock this account?",
          body: `${user.email} cannot sign in. Open sessions are revoked. The account is not deleted.`,
          confirm: "Lock",
        }
      : pending === "unlock"
        ? {
            title: "Unlock this account?",
            body: `${user.email} can sign in again. Sessions that were revoked stay revoked until they sign in.`,
            confirm: "Unlock",
          }
        : pending === "revoke"
          ? {
              title: "Revoke sessions?",
              body: `${user.email} is signed out everywhere. The password does not change.`,
              confirm: "Revoke sessions",
            }
          : {
              title: "Issue a reset link?",
              body: `The current password for ${user.email} keeps working until the link is used. If email is off, the link is shown once and is not stored.`,
              confirm: "Issue link",
            };

  return (
    <div className="flex flex-col items-end gap-2">
      <DropdownMenu>
        <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${user.email}`} />}>
          <MoreHorizontal className="size-4" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {user.status === "active" ? (
            <DropdownMenuItem variant="destructive" onClick={() => setPending("lock")}>
              <Lock />
              Lock
            </DropdownMenuItem>
          ) : (
            <DropdownMenuItem onClick={() => setPending("unlock")}>
              <Unlock />
              Unlock
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onClick={() => setPending("revoke")}>
            <ShieldOff />
            Revoke sessions
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            disabled={user.is_platform_admin || user.status !== "active"}
            onClick={() => setPending("reset")}
          >
            <KeyRound />
            Reset link
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog open={pending !== null} onOpenChange={(open) => { if (!open) close(); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{copy.title}</DialogTitle>
            <DialogDescription>{copy.body}</DialogDescription>
          </DialogHeader>
          {needsReason ? (
            <div className="grid gap-1.5">
              <Label htmlFor={`reason-${user.id}`}>Reason</Label>
              <Input
                id={`reason-${user.id}`}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                autoComplete="off"
              />
              <p className="text-xs text-muted-foreground">At least 3 characters. This is stored on the audit row.</p>
            </div>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" size="sm" onClick={close} disabled={busy}>
              Cancel
            </Button>
            <Button
              type="button"
              size="sm"
              variant={pending === "lock" ? "destructive" : "default"}
              disabled={busy || (needsReason && !reasonOk)}
              onClick={() => void confirm()}
            >
              {busy ? "Working…" : copy.confirm}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {reset?.delivery === "console_link" && reset.reset_url ? (
        <Alert className="w-72 text-left">
          <AlertDescription>
            <p>Send this link now. It works once and is not shown again.</p>
            <Input readOnly value={reset.reset_url} className="mt-2 font-mono text-xs" onFocus={(e) => e.target.select()} />
          </AlertDescription>
        </Alert>
      ) : null}
      {reset?.delivery === "email" ? <p className="text-xs text-muted-foreground">The reset link was emailed.</p> : null}
      {note ? (
        <p role="status" className="max-w-56 text-right text-xs text-muted-foreground">
          {note}
        </p>
      ) : null}
    </div>
  );
}
