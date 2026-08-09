"use client";

import { useCallback, useEffect, useState } from "react";
import { Building2, ChevronsUpDown, Loader2 } from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type OrgMembership,
} from "@/lib/api";
import { setAdminToken } from "@/lib/auth-storage";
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

export function OrgSwitcher({
  token,
  onSwitched,
}: {
  token: string;
  onSwitched?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<OrgMembership[]>([]);
  const [currentOrgId, setCurrentOrgId] = useState<string>("");
  const [loading, setLoading] = useState(false);
  const [switching, setSwitching] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await authFetch("/v1/auth/memberships", token);
      if (!res.ok) return;
      const body = await res.json();
      setItems(body.items ?? []);
      setCurrentOrgId(body.current_org_id ?? "");
    } finally {
      setLoading(false);
    }
  }, [token]);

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
      if (body.access_token) {
        setAdminToken(body.access_token);
        toast.success(`Switched to ${body.member?.email ? "org" : "workspace"}`);
        setOpen(false);
        onSwitched?.();
        // Hard refresh so all pages reload org-scoped data
        window.location.reload();
      }
    } catch {
      toast.error("Network error switching org");
    } finally {
      setSwitching(null);
    }
  };

  const current = items.find((i) => i.org_id === currentOrgId);

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-w-[11rem] truncate"
          title="Switch organization"
        >
          <Building2 className="size-3.5 shrink-0" />
          <span className="truncate text-xs">
            {current?.org_name || "Workspace"}
          </span>
          <ChevronsUpDown className="size-3.5 shrink-0 opacity-60" />
        </Button>
      </SheetTrigger>
      <SheetContent side="right" className="w-full sm:max-w-sm p-6">
        <SheetHeader className="text-left p-0 mb-4">
          <SheetTitle className="normal-case tracking-tight">
            Organizations
          </SheetTitle>
          <SheetDescription>
            Switch the active business entity for this login.
          </SheetDescription>
        </SheetHeader>

        {loading ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground py-8">
            <Loader2 className="size-4 animate-spin" /> Loading…
          </div>
        ) : items.length === 0 ? (
          <p className="text-sm text-muted-foreground py-6">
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
                    disabled={switching === m.org_id}
                    onClick={() => void switchTo(m.org_id)}
                    className="w-full flex items-center justify-between gap-2 rounded-none border border-border bg-card/40 px-3 py-3 text-left text-sm hover:bg-sidebar-accent/60 transition-colors"
                  >
                    <div className="min-w-0">
                      <p className="font-medium truncate">{m.org_name}</p>
                      <p className="text-[10px] text-muted-foreground font-mono truncate">
                        {m.org_id.slice(0, 8)}…
                      </p>
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      <Badge variant="outline" className="uppercase text-[10px]">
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
