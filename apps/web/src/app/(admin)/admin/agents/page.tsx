"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Bluetooth,
  Loader2,
  Power,
  Printer,
  RefreshCw,
  Users,
} from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  CreateAgentSheet,
  TopupAgentWalletSheet,
} from "@/components/admin/agent-management-sheet";
import { VoucherPrintGrid } from "@/components/admin/voucher-print-grid";
import {
  authFetch,
  formatNaira,
  newIdempotencyKey,
  type Agent,
  type PortalPackage,
} from "@/lib/api";
import { buildVoucherEscPos, printThermalEscPos } from "@/lib/ble-thermal";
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
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";

export default function AdminAgentsPage() {
  const { token, logout } = useAdminSession();
  const [agents, setAgents] = useState<Agent[]>([]);
  const [packages, setPackages] = useState<PortalPackage[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [selectedPkgId, setSelectedPkgId] = useState("");
  const [quantity, setQuantity] = useState("10");
  const [batchIssuing, setBatchIssuing] = useState(false);
  const [issuedCodes, setIssuedCodes] = useState<string[]>([]);
  const [issuedPackageName, setIssuedPackageName] = useState("");
  const [statusBusyId, setStatusBusyId] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [aRes, pRes] = await Promise.all([
        authFetch("/v1/agents", token),
        authFetch("/v1/packages", token),
      ]);

      if (aRes.ok) {
        const aBody = await aRes.json();
        setAgents(aBody.items ?? aBody ?? []);
      }
      if (pRes.ok) {
        const pBody = await pRes.json();
        setPackages(pBody.items ?? pBody ?? []);
      }
    } catch {
      setError("Could not load agent data.");
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      void loadData();
    }, 0);
    return () => window.clearTimeout(t);
  }, [loadData]);

  const handleIssueVoucherBatch = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedPkgId || !quantity) return;

    setBatchIssuing(true);
    setIssuedCodes([]);
    try {
      const res = await authFetch("/v1/agents/me/vouchers/batches", token, {
        method: "POST",
        headers: { "Idempotency-Key": newIdempotencyKey("batch") },
        body: JSON.stringify({
          package_id: selectedPkgId,
          quantity: parseInt(quantity, 10) || 10,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Failed to issue voucher batch");
        return;
      }

      const body = await res.json();
      const codes = (body.vouchers ?? [])
        .map((v: { code?: string }) => v.code)
        .filter(Boolean) as string[];
      setIssuedCodes(codes);
      const pkg = packages.find((p) => p.id === selectedPkgId);
      setIssuedPackageName(pkg?.name ?? "");
      toast.success(`Batch issued: ${codes.length} voucher codes created`);
      void loadData();
    } catch {
      toast.error("Network error issuing vouchers");
    } finally {
      setBatchIssuing(false);
    }
  };

  const toggleAgentStatus = async (ag: Agent) => {
    const next = ag.status === "active" ? "disabled" : "active";
    if (
      !confirm(
        next === "disabled"
          ? `Disable agent ${ag.name}?`
          : `Re-enable agent ${ag.name}?`,
      )
    ) {
      return;
    }
    setStatusBusyId(ag.id);
    try {
      const res = await authFetch(`/v1/agents/${ag.id}`, token, {
        method: "PATCH",
        body: JSON.stringify({ status: next }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not update agent");
        return;
      }
      toast.success(next === "disabled" ? "Agent disabled" : "Agent enabled");
      void loadData();
    } catch {
      toast.error("Network error");
    } finally {
      setStatusBusyId(null);
    }
  };

  const totalAgentFloat = agents.reduce(
    (acc, a) => acc + (a.wallet_balance_kobo ?? 0),
    0,
  );

  return (
    <AdminShell
      title="Agent Network & Vouchers"
      subtitle="POS agent float capital, commission tracking, and voucher batch generation"
      onLogout={logout}
    >
      <div className="w-full space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight">Agent Network</h2>
            <p className="text-sm text-muted-foreground">
              Total float capital in market:{" "}
              <strong className="text-primary font-mono">
                {formatNaira(totalAgentFloat)}
              </strong>
            </p>
          </div>
          <div className="flex items-center gap-2">
            <CreateAgentSheet token={token} onSuccess={() => void loadData()} />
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
        </div>

        {error && (
          <Alert variant="destructive">
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <Card size="sm">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Users className="size-4 text-primary" />
              Active Kiosk & Retail Agents ({agents.length})
            </CardTitle>
            <CardDescription>
              Agents buy voucher float and sell prepaid codes to physical
              customers.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {loading && agents.length === 0 ? (
              <Skeleton className="h-32 w-full" />
            ) : agents.length === 0 ? (
              <p className="text-xs text-muted-foreground py-6 text-center">
                No agents created yet. Click &quot;Add Agent&quot; above to
                register your first POS retail kiosk.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Agent / Kiosk</TableHead>
                    <TableHead>Phone</TableHead>
                    <TableHead>Commission</TableHead>
                    <TableHead>Wallet Float</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {agents.map((ag) => (
                    <TableRow key={ag.id}>
                      <TableCell className="font-medium">{ag.name}</TableCell>
                      <TableCell className="font-mono text-xs">
                        {ag.phone}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        <Badge variant="outline">{ag.commission_rate}%</Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs font-semibold text-primary">
                        {formatNaira(ag.wallet_balance_kobo ?? 0)}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            ag.status === "active" ? "default" : "outline"
                          }
                          className="text-[10px]"
                        >
                          {ag.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          <TopupAgentWalletSheet
                            token={token}
                            agent={ag}
                            onSuccess={() => void loadData()}
                          />
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            disabled={statusBusyId === ag.id}
                            onClick={() => void toggleAgentStatus(ag)}
                            title={
                              ag.status === "active" ? "Disable" : "Enable"
                            }
                          >
                            {statusBusyId === ag.id ? (
                              <Loader2 className="size-3.5 animate-spin" />
                            ) : (
                              <Power className="size-3.5" />
                            )}
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card size="sm" className="border-border">
          <CardHeader>
            <CardTitle className="normal-case tracking-tight text-base flex items-center gap-2">
              <Printer className="size-4 text-indigo-500" />
              Voucher Batch Generator & A4 Print
            </CardTitle>
            <CardDescription>
              Generate printable voucher code batches for physical distribution.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <form
              onSubmit={handleIssueVoucherBatch}
              className="grid gap-4 sm:grid-cols-3 items-end"
            >
              <div className="space-y-2">
                <Label htmlFor="v-pkg">Select Package Tariff</Label>
                <select
                  id="v-pkg"
                  className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-hidden focus:ring-2 focus:ring-ring"
                  value={selectedPkgId}
                  onChange={(e) => setSelectedPkgId(e.target.value)}
                  required
                >
                  <option value="">Select package...</option>
                  {packages.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} ({formatNaira(p.price_kobo)})
                    </option>
                  ))}
                </select>
              </div>

              <div className="space-y-2">
                <Label htmlFor="v-qty">Quantity (1 - 500)</Label>
                <Input
                  id="v-qty"
                  type="number"
                  min="1"
                  max="500"
                  value={quantity}
                  onChange={(e) => setQuantity(e.target.value)}
                  required
                />
              </div>

              <div>
                <Button
                  type="submit"
                  disabled={batchIssuing || !selectedPkgId}
                  className="w-full"
                >
                  {batchIssuing && <Loader2 className="size-4 animate-spin" />}
                  Generate Batch
                </Button>
              </div>
            </form>

            {issuedCodes.length > 0 && (
              <div className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2 print:hidden">
                  <p className="text-xs font-semibold text-primary">
                    Generated Voucher Codes ({issuedCodes.length})
                  </p>
                  <div className="flex gap-2">
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={() => {
                        navigator.clipboard.writeText(issuedCodes.join("\n"));
                        toast.success("Codes copied to clipboard");
                      }}
                    >
                      Copy Codes
                    </Button>
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={async () => {
                        try {
                          const payload = buildVoucherEscPos({
                            title: "Syntropy Voucher",
                            packageName: issuedPackageName,
                            codes: issuedCodes,
                            footer: "Thank you",
                          });
                          const result = await printThermalEscPos(payload);
                          if (result.written) {
                            toast.success(`Printed on ${result.deviceName}`);
                          } else {
                            toast.message(
                              `Printer: ${result.deviceName}${result.note ? ` — ${result.note}` : ""}`,
                            );
                          }
                        } catch (e) {
                          toast.error(
                            e instanceof Error
                              ? e.message
                              : "BLE print cancelled",
                          );
                        }
                      }}
                    >
                      <Bluetooth className="size-3.5" />
                      Thermal BLE
                    </Button>
                  </div>
                </div>
                <VoucherPrintGrid
                  codes={issuedCodes}
                  packageName={issuedPackageName}
                />
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
