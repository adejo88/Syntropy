"use client";

import { useCallback, useEffect, useState } from "react";
import { Building2, ChevronsUpDown, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type OrgMembership } from "@/lib/api";
import { setAdminMember, setAdminToken } from "@/lib/auth-storage";
import { accessTokenAfterSwitch } from "@/lib/org-switch";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Badge } from "@/components/ui/badge";
import { useSettingsEdit } from "@/components/admin/settings/settings-change-guard";

export function OrgSwitcher({
  token,
  onSwitched,
}: {
  token: string;
  onSwitched?: () => void;
}) {
  const request = useSettingsEdit(false);
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<OrgMembership[]>([]);
  const [currentOrgId, setCurrentOrgId] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [switching, setSwitching] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await authFetch("/v1/auth/memberships", token);
      if (!res.ok) {
        toast.error("Could not load workspaces");
        return;
      }
      const body = await res.json();
      setItems(body.items ?? []);
      setCurrentOrgId(body.current_org_id ?? "");
    } catch {
      toast.error("Could not load workspaces");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(t);
  }, [load]);

  useEffect(() => {
    if (!open) return;
    const t = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(t);
  }, [open, load]);

  const switchTo = async (orgId: string) => {
    if (orgId === currentOrgId) {
      setOpen(false);
      return;
    }
    setSwitching(orgId);
    try {
      const res = await authFetch("/v1/auth/switch-org", token, {
        method: "POST",
        body: JSON.stringify({ org_id: orgId }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not switch organization");
        return;
      }
      const body = await res.json();
      const next = accessTokenAfterSwitch(token, body.access_token);
      if (typeof body.access_token === "string" && body.access_token.trim() !== "") {
        setAdminToken(next);
      }
      if (body.member?.role || body.member?.email) {
        setAdminMember({ role: body.member.role, email: body.member.email });
      }
      const name =
        items.find((i) => i.org_id === orgId)?.org_name || "workspace";
      toast.success(`Switched to ${name}`);
      setOpen(false);
      onSwitched?.();
      window.location.assign("/admin");
    } catch {
      toast.error("Network error switching org");
    } finally {
      setSwitching(null);
    }
  };

  const current = items.find((i) => i.org_id === currentOrgId);

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger
        render={
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="max-w-[14rem] truncate"
          />
        }
        title="Switch workspace"
      >
        <Building2 className="size-3.5 shrink-0" />
        <span className="truncate text-xs">
          {current?.org_name || (loading ? "Loading…" : "Workspace")}
        </span>
        <ChevronsUpDown className="size-3.5 shrink-0 opacity-60" />
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-sm p-6">
        <SheetHeader className="text-left p-0 mb-4">
          <SheetTitle className="normal-case tracking-tight">
            Workspaces
          </SheetTitle>
          <SheetDescription>
            Switch the active organization for this login.
          </SheetDescription>
        </SheetHeader>

        {loading && items.length === 0 ? (
          <div className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Loading…
          </div>
        ) : items.length === 0 ? (
          <p className="py-6 text-sm text-muted-foreground">
            No organization memberships found.
          </p>
        ) : (
          <ul className="space-y-2">
            {items.map((m) => {
              const active = m.org_id === currentOrgId;
              return (
                <li key={m.org_id}>
                  <button
                    type="button"
                    disabled={!!switching}
                    onClick={() => request(() => void switchTo(m.org_id))}
                    className="flex w-full items-center justify-between gap-2 rounded-none border border-border bg-card/40 px-3 py-3 text-left text-sm transition-colors hover:bg-sidebar-accent/60"
                  >
                    <div className="min-w-0">
                      <p className="truncate font-medium">{m.org_name}</p>
                      <p className="truncate font-mono text-[10px] text-muted-foreground">
                        {m.org_id.slice(0, 8)}…
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <Badge
                        variant="outline"
                        className="text-[10px] uppercase"
                      >
                        {m.role}
                      </Badge>
                      {active ? (
                        <Badge className="text-[10px]">Current</Badge>
                      ) : switching === m.org_id ? (
                        <Loader2 className="size-4 animate-spin" />
                      ) : null}
                    </div>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </SheetContent>
    </Sheet>
  );
}
