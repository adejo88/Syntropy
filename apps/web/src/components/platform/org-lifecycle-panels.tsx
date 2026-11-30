"use client";

import { useEffect, useState } from "react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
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
  clearOrgLimits,
  formatWhen,
  getOrgUsage,
  listOrgMembers,
  message,
  purgeDaysLeft,
  renameOrg,
  setOrgLimits,
  transferOwner,
  undeleteOrg,
  type OrgMember,
  type OrgRow,
  type OrgUsage,
} from "@/lib/platform-api";

type Common = {
  org: OrgRow;
  token: string;
  canWrite: boolean;
  onForbidden: () => void;
  onChanged: () => void;
};

export function OrgMembersPanel({ org, token, canWrite, onForbidden, onChanged }: Common) {
  const [members, setMembers] = useState<OrgMember[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editedName, setEditedName] = useState<string | null>(null);
  const name = editedName ?? org.name;
  const [userID, setUserID] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  useEffect(() => {
    let cancel = false;
    listOrgMembers(org.id, token)
      .then((rows) => {
        if (!cancel) setMembers(rows);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load members."));
        setMembers([]);
      });
    return () => {
      cancel = true;
    };
  }, [org.id, token, onForbidden, note]);

  const candidates = (members ?? []).filter(
    (m) => m.status === "active" && m.user_status === "active" && m.role !== "owner",
  );

  async function run(fn: () => Promise<void>, done: string) {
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
      setNote(message(err, "The change failed."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base font-semibold uppercase tracking-wider">Members</CardTitle>
        <CardDescription>Every membership in this organization. Transfer is limited to an active member.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {error ? <p className="text-sm text-destructive">{error}</p> : null}
        {members && members.length === 0 ? <p className="text-sm text-muted-foreground">No members.</p> : null}
        {members && members.length > 0 ? (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Member</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Membership</TableHead>
                  <TableHead>Account</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {members.map((m) => (
                  <TableRow key={m.user_id}>
                    <TableCell>
                      <span className="font-medium">{m.email}</span>
                      {m.display_name ? (
                        <span className="block text-xs text-muted-foreground">{m.display_name}</span>
                      ) : null}
                    </TableCell>
                    <TableCell>{m.role}</TableCell>
                    <TableCell>{m.status}</TableCell>
                    <TableCell>{m.user_status}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        ) : null}
        {canWrite ? (
          <div className="space-y-3 border-t border-border pt-4">
            <div className="flex flex-wrap items-end gap-2">
              <div className="grid min-w-56 flex-1 gap-1.5">
                <Label htmlFor="org-rename">Name</Label>
                <Input id="org-rename" value={name} onChange={(e) => setEditedName(e.target.value)} />
              </div>
              <Button
                type="button"
                variant="outline"
                disabled={busy || name.trim() === org.name || name.trim().length < 2}
                onClick={() => void run(() => renameOrg(org.id, name.trim(), token), "Renamed.")}
              >
                Rename
              </Button>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              <div className="grid gap-1.5">
                <Label htmlFor="new-owner">New owner</Label>
                <select
                  id="new-owner"
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
                  value={userID}
                  onChange={(e) => setUserID(e.target.value)}
                  disabled={members === null}
                >
                  <option value="">
                    {members === null ? "Loading members…" : candidates.length ? "Choose a member" : "No eligible members"}
                  </option>
                  {candidates.map((m) => (
                    <option key={m.user_id} value={m.user_id}>
                      {m.display_name ? `${m.display_name} · ` : ""}
                      {m.email} ({m.role})
                    </option>
                  ))}
                </select>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="owner-confirm">Type {org.name} to confirm</Label>
                <Input id="owner-confirm" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
              </div>
            </div>
            <Button
              type="button"
              variant="outline"
              disabled={busy || !userID || confirm !== org.name}
              onClick={() =>
                void run(
                  () => transferOwner(org.id, userID, confirm, token),
                  "Ownership transferred. The previous owner is now an admin.",
                )
              }
            >
              Transfer ownership
            </Button>
          </div>
        ) : null}
        {note ? (
          <p role="status" className="text-sm">
            {note}
          </p>
        ) : null}
      </CardContent>
    </Card>
  );
}

export function OrgUsagePanel({ org, token, canWrite, onForbidden, onChanged }: Common) {
  const [usage, setUsage] = useState<OrgUsage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reason, setReason] = useState("");
  const [sites, setSites] = useState("");
  const [routers, setRouters] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  function load() {
    getOrgUsage(org.id, token)
      .then(setUsage)
      .catch((err: unknown) => {
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load usage."));
      });
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [org.id, token]);

  async function save() {
    setBusy(true);
    setNote(null);
    try {
      await setOrgLimits(org.id, token, {
        reason: reason.trim(),
        max_sites: sites ? Number(sites) : null,
        max_routers: routers ? Number(routers) : null,
      });
      setNote("Limits saved. Caps are displayed; they are not enforced on create in Phase 1.");
      load();
      onChanged();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setNote(message(err, "Could not save limits."));
    } finally {
      setBusy(false);
    }
  }

  async function clear() {
    setBusy(true);
    setNote(null);
    try {
      await clearOrgLimits(org.id, token);
      setNote("Override cleared.");
      load();
      onChanged();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setNote(message(err, "Could not clear limits."));
    } finally {
      setBusy(false);
    }
  }

  const over = (used: number, max: number | null) => max != null && used >= max;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base font-semibold uppercase tracking-wider">Usage and limits</CardTitle>
        <CardDescription>
          Plan {usage?.plan_code ?? org.plan_code ?? "—"}. Limits are shown for operators; they are not enforced on site or router create in Phase 1.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        {error ? <p className="text-destructive">{error}</p> : null}
        {usage ? (
          <ul className="grid gap-1 sm:grid-cols-2">
            <li className={over(usage.sites, usage.max_sites) ? "text-destructive" : ""}>
              Sites {usage.sites}
              {usage.max_sites != null ? ` / ${usage.max_sites}` : ""}
              {over(usage.sites, usage.max_sites) ? " (at or over limit)" : ""}
            </li>
            <li className={over(usage.routers, usage.max_routers) ? "text-destructive" : ""}>
              Routers {usage.routers} ({usage.routers_online} online)
              {usage.max_routers != null ? ` / ${usage.max_routers}` : ""}
              {over(usage.routers, usage.max_routers) ? " (at or over limit)" : ""}
            </li>
            <li>Members {usage.members}</li>
            <li>Vouchers sold (30d) {usage.vouchers_sold_30d}</li>
            <li>Active sessions {usage.active_sessions}</li>
          </ul>
        ) : null}
        {usage?.override ? (
          <p className="text-xs text-muted-foreground">
            Override: {usage.override.reason}
            {usage.override.expires_at ? ` · expires ${formatWhen(usage.override.expires_at)}` : ""}
          </p>
        ) : null}
        {canWrite ? (
          <div className="grid gap-2 sm:grid-cols-3">
            <div className="grid gap-1.5">
              <Label htmlFor="lim-sites">Max sites</Label>
              <Input id="lim-sites" type="number" min={1} max={10000} value={sites} onChange={(e) => setSites(e.target.value)} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="lim-routers">Max routers</Label>
              <Input id="lim-routers" type="number" min={1} max={10000} value={routers} onChange={(e) => setRouters(e.target.value)} />
            </div>
            <div className="grid gap-1.5 sm:col-span-3">
              <Label htmlFor="lim-reason">Reason</Label>
              <Input id="lim-reason" value={reason} onChange={(e) => setReason(e.target.value)} />
            </div>
            <div className="flex gap-2 sm:col-span-3">
              <Button type="button" size="sm" disabled={busy || reason.trim().length < 3 || (!sites && !routers)} onClick={() => void save()}>
                Set override
              </Button>
              <Button type="button" size="sm" variant="outline" disabled={busy || !usage?.override} onClick={() => void clear()}>
                Clear override
              </Button>
            </div>
          </div>
        ) : null}
        {note ? <p role="status">{note}</p> : null}
      </CardContent>
    </Card>
  );
}

export function OrgUndeletePanel({ org, token, canWrite, onForbidden, onChanged }: Common) {
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const days = purgeDaysLeft(org.purge_after);
  const purged = Boolean(org.purged_at);
  const deleted = Boolean(org.deleted_at) && !purged;

  if (!deleted && !purged) return null;

  async function restore() {
    setBusy(true);
    setError(null);
    try {
      await undeleteOrg(org.id, confirm, token);
      onChanged();
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not restore the organization."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Alert variant={purged ? "destructive" : "default"}>
      <AlertTitle>{purged ? "Purged" : "Soft-deleted"}</AlertTitle>
      <AlertDescription className="space-y-3">
        {purged ? (
          <p>This organization’s data was purged after the 30-day window and cannot be restored.</p>
        ) : (
          <p>
            Sign-in and portal sales are refused. You can restore it
            {days != null ? ` for ${days} more day${days === 1 ? "" : "s"}` : " within 30 days"}
            . After that a worker purge removes tenant data and keeps a tombstone and the audit history.
          </p>
        )}
        {canWrite && deleted ? (
          <div className="flex flex-wrap items-end gap-2">
            <div className="grid gap-1.5">
              <Label htmlFor="undelete-name">Type {org.name} to restore</Label>
              <Input id="undelete-name" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
            </div>
            <Button type="button" disabled={busy || confirm !== org.name} onClick={() => void restore()}>
              {busy ? "Restoring…" : "Restore organization"}
            </Button>
          </div>
        ) : null}
        {error ? <p className="text-destructive">{error}</p> : null}
      </AlertDescription>
    </Alert>
  );
}
