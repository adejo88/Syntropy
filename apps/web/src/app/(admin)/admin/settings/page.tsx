"use client";

import { useCallback, useEffect, useState } from "react";
import { Activity, Building2, Loader2, RefreshCw, Shield, UserPlus, Users } from "lucide-react";
import { toast } from "sonner";
import { AdminLogin } from "@/components/admin/admin-login";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, type AuditLog, type OrgMember, type OrgProfile } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export default function AdminSettingsPage() {
  const { token, login, logout, isAuthed } = useAdminSession();
  const [org, setOrg] = useState<OrgProfile | null>(null);
  const [members, setMembers] = useState<OrgMember[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Invite member form state
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState<"owner" | "manager" | "cashier" | "viewer">("manager");
  const [inviting, setInviting] = useState(false);

  // Grace policy form state
  const [graceEnabled, setGraceEnabled] = useState(true);
  const [graceMaxSec, setGraceMaxSec] = useState("300");
  const [savingPolicy, setSavingPolicy] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [oRes, mRes, aRes] = await Promise.all([
        authFetch("/v1/orgs/me", token),
        authFetch("/v1/orgs/me/members", token),
        authFetch("/v1/orgs/me/audit-logs?limit=15", token),
      ]);

      if (oRes.ok) {
        const oData = await oRes.json();
        setOrg(oData);
        if (oData.grace_policy) {
          setGraceEnabled(oData.grace_policy.enabled ?? true);
          setGraceMaxSec(String(oData.grace_policy.max_duration_sec ?? 300));
        }
      }
      if (mRes.ok) {
        const mData = await mRes.json();
        setMembers(mData.items ?? mData ?? []);
      }
      if (aRes.ok) {
        const aData = await aRes.json();
        setAuditLogs(aData.items ?? []);
      }
    } catch {
      setError("Could not load organization profile.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    if (!isAuthed) return;
    const t = window.setTimeout(() => {
      void loadData();
    }, 0);
    return () => window.clearTimeout(t);
  }, [isAuthed, loadData]);

  const handleInviteMember = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!inviteEmail.trim()) return;

    setInviting(true);
    try {
      const res = await authFetch("/v1/orgs/me/members", token, {
        method: "POST",
        body: JSON.stringify({
          email: inviteEmail.trim(),
          role: inviteRole,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not invite team member");
        return;
      }

      setInviteEmail("");
      toast.success(`Invited ${inviteEmail} as ${inviteRole}`);
      void loadData();
    } catch {
      toast.error("Network error");
    } finally {
      setInviting(false);
    }
  };

  const handleSaveGracePolicy = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingPolicy(true);
    try {
      const res = await authFetch("/v1/orgs/me", token, {
        method: "PATCH",
        body: JSON.stringify({
          grace_policy: {
            enabled: graceEnabled,
            max_duration_sec: parseInt(graceMaxSec, 10) || 300,
            payment_intent_ttl_sec: 3600,
            late_fulfill_days: 7,
          },
        }),
      });

      if (res.ok) {
        toast.success("Grace access policy updated");
        void loadData();
      } else {
        toast.error("Failed to update policy");
      }
    } catch {
      toast.error("Network error");
    } finally {
      setSavingPolicy(false);
    }
  };

  if (!isAuthed) {
    return <AdminLogin onSuccess={login} />;
  }

  return (
    <AdminShell
      title="Organization & Settings"
      subtitle="Org profile, Grace policy parameters, Team members, and Audit logs"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Org Configuration</h2>
            <p className="text-sm text-muted-foreground">
              Organization: <strong className="text-foreground">{org?.name || "Lab WISP"}</strong>
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void loadData()}
            disabled={loading}
          >
            {loading ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            Refresh
          </Button>
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <div className="grid gap-6 md:grid-cols-2">
          {/* Org Profile & Grace Policy */}
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <Building2 className="size-4 text-primary" />
                Org Profile & Grace Access Policy
              </CardTitle>
              <CardDescription>
                Configure instant grace connectivity for bank transfers while Paystack settles.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={handleSaveGracePolicy} className="space-y-4">
                <div className="space-y-2">
                  <Label>Organization Name</Label>
                  <Input value={org?.name || ""} readOnly className="bg-muted/50" />
                </div>

                <div className="space-y-2 border-t border-border pt-3">
                  <div className="flex items-center justify-between">
                    <Label htmlFor="grace-toggle" className="font-semibold text-xs uppercase text-muted-foreground">
                      Bank Transfer Grace Access
                    </Label>
                    <input
                      id="grace-toggle"
                      type="checkbox"
                      className="size-4 accent-primary"
                      checked={graceEnabled}
                      onChange={(e) => setGraceEnabled(e.target.checked)}
                    />
                  </div>
                  <p className="text-xs text-muted-foreground">
                    Grants instant internet access for 5 minutes when customer selects Bank Transfer on captive portal.
                  </p>
                </div>

                <div className="space-y-2">
                  <Label htmlFor="grace-sec">Max Grace Duration (Seconds)</Label>
                  <Input
                    id="grace-sec"
                    type="number"
                    min="60"
                    max="900"
                    value={graceMaxSec}
                    onChange={(e) => setGraceMaxSec(e.target.value)}
                  />
                </div>

                <Button type="submit" size="sm" disabled={savingPolicy}>
                  {savingPolicy && <Loader2 className="size-4 animate-spin" />}
                  Save Policy
                </Button>
              </form>
            </CardContent>
          </Card>

          {/* Team Members Invite */}
          <Card size="sm">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <Users className="size-4 text-emerald-500" />
                Team Members & Roles ({members.length})
              </CardTitle>
              <CardDescription>Invite managers, cashiers, or operators to your workspace.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <form onSubmit={handleInviteMember} className="flex gap-2">
                <Input
                  type="email"
                  placeholder="colleague@example.com"
                  value={inviteEmail}
                  onChange={(e) => setInviteEmail(e.target.value)}
                  required
                  className="flex-1"
                />
                <select
                  className="rounded-md border border-input bg-background px-2 py-1 text-xs"
                  value={inviteRole}
                  onChange={(e) => setInviteRole(e.target.value as "owner" | "manager" | "cashier" | "viewer")}
                >
                  <option value="manager">Manager</option>
                  <option value="cashier">Cashier</option>
                  <option value="viewer">Viewer</option>
                </select>
                <Button type="submit" size="sm" disabled={inviting || !inviteEmail.trim()}>
                  {inviting ? <Loader2 className="size-4 animate-spin" /> : <UserPlus className="size-4" />}
                </Button>
              </form>

              {loading && members.length === 0 ? (
                <Skeleton className="h-20 w-full" />
              ) : (
                <ul className="space-y-2 text-xs">
                  {members.map((m) => (
                    <li key={m.user_id} className="flex items-center justify-between border border-border/70 rounded p-2.5 bg-card/40">
                      <div>
                        <p className="font-medium text-foreground">{m.email}</p>
                        <p className="text-[10px] text-muted-foreground capitalize">Status: {m.status}</p>
                      </div>
                      <Badge variant="outline" className="uppercase text-[10px]">
                        {m.role}
                      </Badge>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>

          {/* Audit Trail */}
          <Card size="sm" className="md:col-span-2">
            <CardHeader>
              <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
                <Activity className="size-4 text-indigo-500" />
                Administrative Audit Logs ({auditLogs.length})
              </CardTitle>
              <CardDescription>Immutable record of system changes and management actions.</CardDescription>
            </CardHeader>
            <CardContent>
              {loading && auditLogs.length === 0 ? (
                <Skeleton className="h-32 w-full" />
              ) : auditLogs.length === 0 ? (
                <p className="text-xs text-muted-foreground py-6 text-center">No audit logs recorded yet.</p>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Timestamp</TableHead>
                      <TableHead>Action</TableHead>
                      <TableHead>Target Type</TableHead>
                      <TableHead>Actor User ID</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {auditLogs.map((log) => (
                      <TableRow key={log.id}>
                        <TableCell className="font-mono text-xs">
                          {new Date(log.created_at).toLocaleString()}
                        </TableCell>
                        <TableCell className="font-mono text-xs font-semibold text-primary">
                          {log.action}
                        </TableCell>
                        <TableCell className="font-mono text-xs">
                          <Badge variant="outline">{log.target_type}</Badge>
                        </TableCell>
                        <TableCell className="font-mono text-[10px] text-muted-foreground">
                          {log.actor_user_id.slice(0, 8)}…
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </AdminShell>
  );
}
