"use client";

import { useState, type FormEvent } from "react";
import {
  Info,
  ShieldAlert,
  ShieldCheck,
  UserMinus,
  UserPlus,
  Users,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { PlatformGuard } from "@/components/admin/platform-guard";
import {
  getTokenClaims,
  useAdminSession,
} from "@/components/admin/use-admin-session";
import {
  authFailed,
  grantAdmin,
  message,
  revokeAdmin,
} from "@/lib/platform-api";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

type AdminRow = { user_id: string; email: string };

export default function PlatformAdminsPage() {
  const { token, logout } = useAdminSession();

  return (
    <PlatformGuard>
      <AdminShell
        title="Platform Owners"
        subtitle="Manage root authority administrator credentials"
        onLogout={logout}
      >
        <AdminsContent
          token={token ?? ""}
          onForbidden={() => logout("Session expired or unauthorized")}
        />
      </AdminShell>
    </PlatformGuard>
  );
}

function AdminsContent({
  token,
  onForbidden,
}: {
  token: string;
  onForbidden: () => void;
}) {
  const claims = token ? getTokenClaims(token) : null;
  const initialAdmins: AdminRow[] = claims?.sub
    ? [{ user_id: claims.sub, email: claims.email || "This sign-in" }]
    : [];

  const [rows, setRows] = useState<AdminRow[]>(initialAdmins);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [grantEmail, setGrantEmail] = useState("");
  const [revokeTarget, setRevokeTarget] = useState<AdminRow | null>(null);

  async function handleGrant(e: FormEvent) {
    e.preventDefault();
    const email = grantEmail.trim().toLowerCase();
    if (!email || !token) return;

    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      const granted = await grantAdmin(email, token);
      setRows((current) => {
        if (current.some((r) => r.user_id === granted.user_id)) return current;
        return [...current, { user_id: granted.user_id, email }];
      });
      setSuccess(`Platform administrator rights granted to ${email}.`);
      setGrantEmail("");
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not grant platform administrator."));
    } finally {
      setBusy(false);
    }
  }

  async function handleConfirmRevoke(row: AdminRow) {
    if (!token) return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      await revokeAdmin(row.user_id, token);
      setRows((current) => current.filter((r) => r.user_id !== row.user_id));
      setSuccess(`Platform administrator rights revoked for ${row.email}.`);
      setRevokeTarget(null);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not revoke platform administrator."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-8">
      <div>
        <h2 className="text-xl font-semibold tracking-tight uppercase">
          Platform Administrators
        </h2>
        <p className="mt-1 text-xs text-muted-foreground max-w-2xl">
          Accounts holding root authority over the Syntropy deployment. Platform
          owners can inspect all tenant databases, issue activation codes, and
          manage platform subscriptions.
        </p>
      </div>

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Operation Notice</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      {success ? (
        <Alert>
          <ShieldCheck className="size-4 text-emerald-500" />
          <AlertTitle className="text-emerald-500">Operation Succeeded</AlertTitle>
          <AlertDescription className="text-xs text-emerald-600">
            {success}
          </AlertDescription>
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
        <Card className="md:col-span-1">
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
              <UserPlus className="size-4 text-primary" />
              <span>Grant Platform Admin</span>
            </CardTitle>
            <CardDescription>
              Authorize an existing user as a platform superadmin
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={(e) => void handleGrant(e)} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-1.5">
                  User Email Address
                </label>
                <input
                  type="email"
                  required
                  placeholder="admin@syntropy.com.ng"
                  value={grantEmail}
                  onChange={(e) => setGrantEmail(e.target.value)}
                  className="w-full border border-input bg-transparent px-3 py-2 text-sm placeholder:text-muted-foreground outline-none focus:border-primary"
                />
              </div>

              <Button
                type="submit"
                disabled={busy || !grantEmail.trim()}
                className="w-full uppercase font-semibold tracking-wider text-xs"
              >
                {busy ? "Granting…" : "Grant Root Admin"}
              </Button>
            </form>
          </CardContent>
        </Card>

        <Card className="md:col-span-2">
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
              <Users className="size-4 text-primary" />
              <span>Active Platform Administrators</span>
            </CardTitle>
            <CardDescription>
              Authenticated accounts bearing the `plat: true` token claim
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Email</TableHead>
                  <TableHead>User ID</TableHead>
                  <TableHead>Authority</TableHead>
                  <TableHead className="text-right">Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => {
                  const isCurrent = row.user_id === claims?.sub;
                  return (
                    <TableRow key={row.user_id}>
                      <TableCell className="font-medium text-xs">
                        <span className="font-semibold">{row.email}</span>
                        {isCurrent && (
                          <span className="ml-2 font-mono text-[10px] text-muted-foreground">
                            (Current)
                          </span>
                        )}
                      </TableCell>

                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {row.user_id.slice(0, 8)}…{row.user_id.slice(-4)}
                      </TableCell>

                      <TableCell>
                        <Badge
                          variant="outline"
                          className="border-primary/40 text-primary font-mono text-[10px]"
                        >
                          Root Admin
                        </Badge>
                      </TableCell>

                      <TableCell className="text-right">
                        {isCurrent ? (
                          <span className="font-mono text-[10px] text-muted-foreground italic">
                            Protected
                          </span>
                        ) : (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setRevokeTarget(row)}
                            disabled={busy}
                            className="h-8 px-2 text-xs text-destructive hover:bg-destructive/10"
                            title="Revoke admin"
                          >
                            <UserMinus className="size-3.5 mr-1" />
                            <span>Revoke</span>
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>

      <Alert>
        <Info className="size-4 text-primary" />
        <AlertTitle className="text-xs uppercase tracking-wider">
          Security and Auditing Notice
        </AlertTitle>
        <AlertDescription className="text-xs leading-relaxed">
          Granting platform administrator privileges gives the account complete
          visibility across all tenant organizations. All grant and revoke
          actions are immutably written to the platform audit log.
        </AlertDescription>
      </Alert>

      {/* Revoke Confirmation Dialog */}
      <Dialog
        open={revokeTarget !== null}
        onOpenChange={(open) => !open && setRevokeTarget(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="uppercase font-semibold tracking-wider text-destructive">
              Revoke Platform Privileges
            </DialogTitle>
            <DialogDescription className="text-xs leading-relaxed pt-2">
              Are you sure you want to revoke platform administrator authority
              from <span className="font-semibold">{revokeTarget?.email}</span>?
              They will no longer have access to the platform console or tenant
              management.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setRevokeTarget(null)}
            >
              Cancel
            </Button>
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              onClick={() => {
                if (revokeTarget) void handleConfirmRevoke(revokeTarget);
              }}
            >
              {busy ? "Revoking…" : "Confirm Revoke"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
