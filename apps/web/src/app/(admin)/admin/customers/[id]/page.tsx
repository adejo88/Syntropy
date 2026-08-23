"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import {
  ArrowLeft,
  Download,
  Loader2,
  RefreshCw,
  Save,
  ShieldOff,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatBytes } from "@/lib/api";
import { Button, buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type Customer = {
  id: string;
  phone: string;
  name?: string | null;
  email?: string | null;
  notes?: string | null;
  status: string;
  consent_marketing?: boolean;
};

type EntRow = {
  id: string;
  status: string;
  service_type: string;
  source: string;
  starts_at: string;
  expires_at: string;
  bytes_used: number;
  bytes_limit?: number | null;
};

export default function CustomerProfilePage() {
  const { id } = useParams<{ id: string }>();
  const nav = useRouter();
  const { token, logout } = useAdminSession();
  const [cust, setCust] = useState<Customer | null>(null);
  const [ents, setEnts] = useState<EntRow[]>([]);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [notes, setNotes] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      const [cRes, eRes] = await Promise.all([
        authFetch(`/v1/customers/${id}`, token),
        authFetch(`/v1/customers/${id}/entitlements`, token),
      ]);
      if (!cRes.ok) {
        setError("Customer not found.");
        setCust(null);
        return;
      }
      const c = (await cRes.json()) as Customer;
      setCust(c);
      setName(c.name ?? "");
      setEmail(c.email ?? "");
      setNotes(c.notes ?? "");
      if (eRes.ok) {
        const body = await eRes.json();
        setEnts(body.items ?? []);
      }
    } catch {
      setError("Could not load customer.");
    } finally {
      setLoading(false);
    }
  }, [id, token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  async function save() {
    if (!cust) return;
    setSaving(true);
    try {
      const res = await authFetch(`/v1/customers/${cust.id}`, token, {
        method: "PATCH",
        body: JSON.stringify({ name, email, notes }),
      });
      if (!res.ok) {
        toast.error("Could not save");
        return;
      }
      toast.success("Saved");
      void load();
    } finally {
      setSaving(false);
    }
  }

  async function setStatus(status: "active" | "blocked") {
    if (!cust) return;
    const res = await authFetch(`/v1/customers/${cust.id}`, token, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
    if (!res.ok) {
      toast.error("Could not update status");
      return;
    }
    toast.success(status === "blocked" ? "Customer blocked" : "Customer unblocked");
    void load();
  }

  async function exportJson() {
    if (!cust) return;
    const res = await authFetch(`/v1/customers/${cust.id}/export`, token, {
      method: "POST",
    });
    if (!res.ok) {
      toast.error("Export failed");
      return;
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `customer-${cust.phone}.json`;
    a.click();
    URL.revokeObjectURL(url);
  }

  async function erase() {
    if (!cust) return;
    if (
      !confirm(
        "Erase personal data for this customer? Payments stay in the ledger without the phone.",
      )
    )
      return;
    const res = await authFetch(`/v1/customers/${cust.id}/erase`, token, {
      method: "POST",
    });
    if (!res.ok) {
      toast.error("Erase failed");
      return;
    }
    toast.success("Personal data erased");
    nav.push("/admin/customers");
  }

  return (
    <AdminShell
      title={cust?.phone || "Customer"}
      subtitle="Profile, access history, and NDPR tools"
      onLogout={logout}
    >
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Link
            href="/admin/customers"
            className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
          >
            <ArrowLeft className="size-4" />
            Directory
          </Link>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void load()}
          >
            {loading ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <RefreshCw className="size-4" />
            )}
            Refresh
          </Button>
        </div>

        {error ? (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}

        {cust ? (
          <div className="grid gap-4 lg:grid-cols-2">
            <Card size="sm">
              <CardHeader>
                <div className="flex items-center justify-between gap-2">
                  <CardTitle className="font-mono text-base normal-case tracking-tight">
                    {cust.phone}
                  </CardTitle>
                  <Badge variant="outline" className="uppercase text-[10px]">
                    {cust.status}
                  </Badge>
                </div>
                <CardDescription>
                  Entitlement UUID is still the Wi-Fi identity.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-3">
                <div className="space-y-2">
                  <Label htmlFor="nm">Name</Label>
                  <Input
                    id="nm"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="em">Email</Label>
                  <Input
                    id="em"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="nt">Notes</Label>
                  <Input
                    id="nt"
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                  />
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => void save()}
                    disabled={saving}
                  >
                    <Save className="size-4" />
                    Save
                  </Button>
                  {cust.status === "blocked" ? (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => void setStatus("active")}
                    >
                      Unblock
                    </Button>
                  ) : (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => void setStatus("blocked")}
                    >
                      Block
                    </Button>
                  )}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => void exportJson()}
                  >
                    <Download className="size-4" />
                    Export
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    onClick={() => void erase()}
                  >
                    <ShieldOff className="size-4" />
                    Erase
                  </Button>
                </div>
              </CardContent>
            </Card>

            <Card size="sm">
              <CardHeader>
                <CardTitle className="normal-case tracking-tight text-base">
                  Access
                </CardTitle>
                <CardDescription>
                  Entitlements for this phone.
                </CardDescription>
              </CardHeader>
              <CardContent>
                {ents.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    No entitlements linked yet.
                  </p>
                ) : (
                  <ul className="divide-y divide-border text-sm">
                    {ents.map((e) => (
                      <li key={e.id} className="flex justify-between gap-3 py-2">
                        <div>
                          <p className="font-medium">
                            {e.service_type} · {e.source}
                          </p>
                          <p className="font-mono text-[10px] text-muted-foreground">
                            {e.id.slice(0, 8)} · {formatBytes(e.bytes_used)}
                          </p>
                        </div>
                        <Badge
                          variant="outline"
                          className="h-fit uppercase text-[10px]"
                        >
                          {e.status}
                        </Badge>
                      </li>
                    ))}
                  </ul>
                )}
              </CardContent>
            </Card>
          </div>
        ) : null}
      </div>
    </AdminShell>
  );
}
