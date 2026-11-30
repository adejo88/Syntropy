"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { ShieldAlert, ShieldCheck, UserMinus, UserPlus, Users } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import {
  authFailed,
  formatWhen,
  grantAdmin,
  listAdmins,
  lockUser,
  message,
  resetAdminMfa,
  revokeAdmin,
  setAdminRole,
  unlockUser,
  type PlatformAdminRow,
  type PlatformRole,
} from "@/lib/platform-api";
import { lockReasonSchema } from "@/lib/platform-forms";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function PlatformAdminsPage() {
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Platform admins" subtitle="Who can sign in to this console, and what they can do">
      <AdminsContent token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

type Pending =
  | { kind: "grant"; email: string; role: PlatformRole }
  | { kind: "revoke"; row: PlatformAdminRow }
  | { kind: "role"; row: PlatformAdminRow; role: PlatformRole }
  | { kind: "mfa"; row: PlatformAdminRow }
  | { kind: "lock"; row: PlatformAdminRow }
  | { kind: "unlock"; row: PlatformAdminRow };

const roleLabel = (r: string) => (r === "superadmin" ? "Superadmin" : r === "support" ? "Support" : r);

function AdminsContent({ token, onForbidden }: { token: string; onForbidden: () => void }) {
  const { canWrite } = usePlatformRole();
  const me = usePlatformSession().claims?.sub;
  const [rows, setRows] = useState<PlatformAdminRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<PlatformRole>("support");
  const [pending, setPending] = useState<Pending | null>(null);
  const [reason, setReason] = useState("");

  const load = useCallback(async () => {
    try {
      setRows(await listAdmins(token));
    } catch (err) {
      if (authFailed(err)) onForbidden();
      else setError(message(err, "Could not load platform admins."));
    }
  }, [token, onForbidden]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  function askGrant(e: FormEvent) {
    e.preventDefault();
    const v = email.trim().toLowerCase();
    if (v) setPending({ kind: "grant", email: v, role });
  }

  async function confirm() {
    if (!pending) return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      if (pending.kind === "grant") {
        await grantAdmin(pending.email, token, pending.role);
        setSuccess(`${pending.email} is now a platform ${roleLabel(pending.role).toLowerCase()}.`);
        setEmail("");
      } else if (pending.kind === "revoke") {
        await revokeAdmin(pending.row.user_id, token);
        setSuccess(`Platform access removed for ${pending.row.email}.`);
      } else if (pending.kind === "role") {
        await setAdminRole(pending.row.user_id, pending.role, token);
        setSuccess(`${pending.row.email} is now ${roleLabel(pending.role)}.`);
      } else if (pending.kind === "mfa") {
        await resetAdminMfa(pending.row.user_id, token);
        setSuccess(`MFA was reset for ${pending.row.email}. They can sign in with a password and enrol again.`);
      } else if (pending.kind === "lock") {
        await lockUser(pending.row.user_id, reason.trim(), token);
        setSuccess(`${pending.row.email} is disabled. Their sessions were revoked.`);
        setReason("");
      } else if (pending.kind === "unlock") {
        await unlockUser(pending.row.user_id, reason.trim(), token);
        setSuccess(`${pending.row.email} is active again.`);
        setReason("");
      }
      setPending(null);
      await load();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "That change was not made."));
      setPending(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      {error && (
        <Alert variant="destructive" role="alert">
          <ShieldAlert className="size-4" aria-hidden />
          <AlertTitle>Not changed</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {success && (
        <Alert role="status">
          <ShieldCheck className="size-4" aria-hidden />
          <AlertTitle>Done</AlertTitle>
          <AlertDescription>{success}</AlertDescription>
        </Alert>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        {canWrite && (
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <UserPlus className="size-4" aria-hidden /> Add a platform admin
              </CardTitle>
              <CardDescription>
                The person needs an existing Syntropy account. Support admins can look but not change anything.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={askGrant} className="space-y-4">
                <div className="space-y-2">
                  <Label htmlFor="grant-email">Email</Label>
                  <Input id="grant-email" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
                </div>
                <fieldset className="space-y-2">
                  <legend className="text-sm font-medium">Role</legend>
                  {(["support", "superadmin"] as const).map((r) => (
                    <label key={r} className="flex items-center gap-2 text-sm">
                      <input type="radio" name="grant-role" value={r} checked={role === r} onChange={() => setRole(r)} />
                      {roleLabel(r)}
                      <span className="text-xs text-muted-foreground">
                        {r === "support" ? "read-only" : "full control, including other admins"}
                      </span>
                    </label>
                  ))}
                </fieldset>
                <Button type="submit" className="w-full" disabled={busy || !email.trim()}>
                  Review and add
                </Button>
              </form>
            </CardContent>
          </Card>
        )}

        <Card className={canWrite ? "lg:col-span-2" : "lg:col-span-3"}>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <Users className="size-4" aria-hidden /> Platform admins
            </CardTitle>
            <CardDescription>Roles are checked against the database on every request.</CardDescription>
          </CardHeader>
          <CardContent>
            {rows === null ? (
              <p className="text-sm text-muted-foreground" role="status">
                Loading…
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Email</TableHead>
                    <TableHead scope="col">Role</TableHead>
                    <TableHead scope="col">MFA</TableHead>
                    <TableHead scope="col">Last sign-in</TableHead>
                    {canWrite && (
                      <TableHead scope="col" className="text-right">
                        Actions
                      </TableHead>
                    )}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => {
                    const self = row.user_id === me;
                    const other: PlatformRole = row.role === "superadmin" ? "support" : "superadmin";
                    const activeSupers = rows.filter((r) => r.role === "superadmin" && r.status === "active").length;
                    const lastSuper = row.role === "superadmin" && row.status === "active" && activeSupers <= 1;
                    return (
                      <TableRow key={row.user_id}>
                        <TableCell className="text-sm">
                          {row.email}
                          {self && <span className="ml-2 text-xs text-muted-foreground">(you)</span>}
                          {row.status !== "active" && (
                            <Badge variant="outline" className="ml-2">
                              {row.status}
                            </Badge>
                          )}
                        </TableCell>
                        <TableCell>
                          <Badge variant={row.role === "superadmin" ? "default" : "outline"}>{roleLabel(row.role)}</Badge>
                        </TableCell>
                        <TableCell className="text-sm">{row.mfa_enrolled ? "On" : "Off"}</TableCell>
                        <TableCell className="text-sm">{formatWhen(row.last_login_at)}</TableCell>
                        {canWrite && (
                          <TableCell className="space-x-1 text-right">
                            {self ? (
                              <span className="text-xs text-muted-foreground">Ask another superadmin to change your role, MFA, or access</span>
                            ) : (
                              <>
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  disabled={busy || lastSuper}
                                  onClick={() => setPending({ kind: "role", row, role: other })}
                                  title={lastSuper ? "The last superadmin cannot be demoted" : undefined}
                                >
                                  Make {roleLabel(other)}
                                </Button>
                                {row.mfa_enrolled ? (
                                  <Button
                                    variant="ghost"
                                    size="sm"
                                    disabled={busy}
                                    onClick={() => setPending({ kind: "mfa", row })}
                                  >
                                    Reset MFA
                                  </Button>
                                ) : null}
                                {row.status === "active" ? (
                                  <Button
                                    variant="ghost"
                                    size="sm"
                                    disabled={busy || lastSuper}
                                    onClick={() => setPending({ kind: "lock", row })}
                                    title={lastSuper ? "The last superadmin cannot be disabled" : undefined}
                                  >
                                    Disable
                                  </Button>
                                ) : (
                                  <Button
                                    variant="ghost"
                                    size="sm"
                                    disabled={busy}
                                    onClick={() => setPending({ kind: "unlock", row })}
                                  >
                                    Enable
                                  </Button>
                                )}
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  disabled={busy || lastSuper}
                                  className="text-destructive"
                                  onClick={() => setPending({ kind: "revoke", row })}
                                  aria-label={`Remove platform access for ${row.email}`}
                                  title={lastSuper ? "The last superadmin cannot be removed" : undefined}
                                >
                                  <UserMinus className="size-3.5" aria-hidden /> Remove
                                </Button>
                              </>
                            )}
                          </TableCell>
                        )}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>

      <Dialog open={pending !== null} onOpenChange={(open) => !open && setPending(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {pending?.kind === "grant"
                ? "Add platform admin?"
                : pending?.kind === "revoke"
                  ? "Remove platform access?"
                  : pending?.kind === "mfa"
                    ? "Reset MFA?"
                    : pending?.kind === "lock"
                      ? "Disable this administrator?"
                      : pending?.kind === "unlock"
                        ? "Enable this administrator?"
                        : "Change role?"}
            </DialogTitle>
            <DialogDescription>
              {pending?.kind === "grant" &&
                `${pending.email} will be able to sign in to this console as ${roleLabel(pending.role)}. ${
                  pending.role === "superadmin" ? "Superadmins can change every tenant and every admin." : "Support admins are read-only."
                }`}
              {pending?.kind === "revoke" && `${pending.row.email} will lose platform access immediately. The last superadmin cannot be removed.`}
              {pending?.kind === "role" && `${pending.row.email} will become ${roleLabel(pending.role)}.`}
              {pending?.kind === "mfa" &&
                `${pending.row.email} will be able to sign in with a password and enrol MFA again. You cannot reset your own MFA.`}
              {pending?.kind === "lock" && `${pending.row.email} will be disabled and all sessions revoked. The last superadmin cannot be disabled.`}
              {pending?.kind === "unlock" && `${pending.row.email} will be able to sign in again.`}
              {" "}This is written to the audit log. Password reset links are never issued for platform administrators.
            </DialogDescription>
          </DialogHeader>
          {(pending?.kind === "lock" || pending?.kind === "unlock") && (
            <div className="grid gap-1.5">
              <Label htmlFor="admin-reason">Reason</Label>
              <Input id="admin-reason" value={reason} onChange={(e) => setReason(e.target.value)} autoComplete="off" />
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setPending(null)}>
              Cancel
            </Button>
            <Button
              variant={pending?.kind === "revoke" || pending?.kind === "lock" ? "destructive" : "default"}
              disabled={
                busy ||
                ((pending?.kind === "lock" || pending?.kind === "unlock") && !lockReasonSchema.safeParse(reason).success)
              }
              onClick={() => void confirm()}
            >
              {busy ? "Working…" : "Confirm"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
