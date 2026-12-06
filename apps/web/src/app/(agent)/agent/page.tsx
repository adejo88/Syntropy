"use client";

import Link from "next/link";
import { useState, useSyncExternalStore } from "react";
import {
  LogOut,
  Printer,
  Ticket,
  Loader2,
} from "lucide-react";
import { toast } from "sonner";
import { apiBase } from "@/lib/api";
import {
  agentLoginSchema,
  issueVoucherBatchSchema,
} from "@/lib/validation";
import { AuthShell } from "@/components/auth/auth-shell";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Separator } from "@/components/ui/separator";
import { cn } from "@/lib/utils";

type Voucher = {
  id: string;
  code: string;
  code_hint: string;
  price_kobo: number;
};

const AGENT_TOKEN_KEY = "syntropy_agent_token";
const AGENT_ID_KEY = "syntropy_agent_id";
const AGENT_BALANCE_KEY = "syntropy_agent_balance";
const AGENT_ORG_NAME_KEY = "syntropy_agent_org_name";

function subscribeStorage(onStoreChange: () => void) {
  window.addEventListener("storage", onStoreChange);
  return () => window.removeEventListener("storage", onStoreChange);
}

function getAgentSnapshot() {
  const token = localStorage.getItem(AGENT_TOKEN_KEY) ?? "";
  const agentId = localStorage.getItem(AGENT_ID_KEY) ?? "";
  const bal = localStorage.getItem(AGENT_BALANCE_KEY);
  const orgName = localStorage.getItem(AGENT_ORG_NAME_KEY) ?? "";
  if (!token || !agentId) {
    return JSON.stringify({ token: "", agentId: "", balance: null, orgName: "" });
  }
  return JSON.stringify({
    token,
    agentId,
    balance: bal != null ? Number(bal) : null,
    orgName,
  });
}

export default function AgentConsole() {
  const stored = useSyncExternalStore(
    subscribeStorage,
    getAgentSnapshot,
    () => JSON.stringify({ token: "", agentId: "", balance: null, orgName: "" }),
  );
  const parsed = JSON.parse(stored) as {
    token: string;
    agentId: string;
    balance: number | null;
    orgName?: string;
  };
  const [session, setSession] = useState<{
    token: string;
    agentId: string;
    balance: number | null;
    orgName: string;
  } | null>(null);
  const token = session?.token ?? parsed.token;
  const agentId = session?.agentId ?? parsed.agentId;
  const balance = session?.balance ?? parsed.balance;
  const orgName = session?.orgName ?? parsed.orgName ?? "";

  const [phone, setPhone] = useState("");
  const [pin, setPin] = useState("");
  const [packageId, setPackageId] = useState("");
  const [qty, setQty] = useState(5);
  const [maxRedemptions, setMaxRedemptions] = useState(1);
  const [unitPrice, setUnitPrice] = useState(50000);
  const [codes, setCodes] = useState<Voucher[]>([]);
  const [printLines, setPrintLines] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function login(e: React.FormEvent) {
    e.preventDefault();
    const parsed = agentLoginSchema.safeParse({ phone, pin });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Check phone and PIN");
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const res = await fetch(`${apiBase()}/v1/auth/agent/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(parsed.data),
      });
      if (!res.ok) {
        setError("Invalid phone number or PIN.");
        return;
      }
      const data = await res.json();
      const signedInOrg =
        typeof data.agent?.org_name === "string" ? data.agent.org_name.trim() : "";
      localStorage.setItem(AGENT_TOKEN_KEY, data.access_token);
      localStorage.setItem(AGENT_ID_KEY, data.agent.id);
      localStorage.setItem(
        AGENT_BALANCE_KEY,
        String(data.agent.wallet_balance_kobo),
      );
      if (signedInOrg) {
        localStorage.setItem(AGENT_ORG_NAME_KEY, signedInOrg);
      } else {
        localStorage.removeItem(AGENT_ORG_NAME_KEY);
      }
      setSession({
        token: data.access_token,
        agentId: data.agent.id,
        balance: data.agent.wallet_balance_kobo,
        orgName: signedInOrg,
      });
      setCodes([]);
      toast.success("Signed in");
    } catch {
      setError("Could not reach API service.");
    } finally {
      setLoading(false);
    }
  }

  async function issue(e: React.FormEvent) {
    e.preventDefault();
    const parsed = issueVoucherBatchSchema.safeParse({
      package_id: packageId,
      quantity: qty,
      max_redemptions: maxRedemptions,
    });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Check package and quantity");
      return;
    }
    setError(null);
    setLoading(true);
    try {
      const res = await fetch(
        `${apiBase()}/v1/agents/${agentId}/vouchers/batches`,
        {
          method: "POST",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
            "Idempotency-Key": crypto.randomUUID(),
          },
          body: JSON.stringify({
            package_id: packageId,
            quantity: qty,
            unit_price_kobo: unitPrice,
            max_redemptions: parsed.data.max_redemptions,
          }),
        },
      );
      if (!res.ok) {
        setError(await res.text());
        return;
      }
      const data = await res.json();
      setCodes(data.vouchers ?? []);
      setPrintLines(data.print?.lines ?? []);
      if (data.agent?.wallet_balance_kobo != null) {
        localStorage.setItem(
          AGENT_BALANCE_KEY,
          String(data.agent.wallet_balance_kobo),
        );
        setSession((prev) => ({
          token: prev?.token ?? token,
          agentId: prev?.agentId ?? agentId,
          balance: data.agent.wallet_balance_kobo,
          orgName: prev?.orgName ?? orgName,
        }));
      }
      toast.success(`Issued ${data.vouchers?.length ?? 0} vouchers`);
    } catch {
      setError("Voucher batch issuance failed.");
    } finally {
      setLoading(false);
    }
  }

  function logout() {
    localStorage.removeItem(AGENT_TOKEN_KEY);
    localStorage.removeItem(AGENT_ID_KEY);
    localStorage.removeItem(AGENT_BALANCE_KEY);
    localStorage.removeItem(AGENT_ORG_NAME_KEY);
    setSession({ token: "", agentId: "", balance: null, orgName: "" });
    setCodes([]);
    setPrintLines([]);
    setError(null);
    toast.info("Signed out");
  }

  function downloadPDFGrid() {
    void import("@/lib/voucher-print").then(({ openVoucherPrintWindow }) => {
      openVoucherPrintWindow(
        codes.map((c) => ({
          code: c.code,
          price_kobo: c.price_kobo,
          package_name: "Wi‑Fi access",
          expires_label: "90 days",
        })),
        { brand: orgName, layout: "a4-compact-24", showQr: true, showPrice: true,
          // Agent sessions carry no site context (org-scoped resellers), and a
          // portal QR without the /p/<slug> path encodes a URL nothing serves.
          // Encode the bare code — it scans to text the guest can type.
          qrTarget: "code-only" },
      );
    });
  }

  async function blePrint() {
    setError(null);
    try {
      const { buildVoucherEscPos, printThermalEscPos } = await import(
        "@/lib/ble-thermal"
      );
      const issuer = orgName.trim() || "Syntropy";
      const payload = buildVoucherEscPos({
        title: `${issuer} Voucher`,
        codes: codes.map((c) => c.code),
        footer: `${issuer} POS`,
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
      setError(e instanceof Error ? e.message : "BLE connection cancelled");
    }
  }

  if (!token) {
    return (
      <AuthShell
        title="Agent sign in"
        description="Voucher desk point of sale"
      >
        <form onSubmit={login} className="space-y-6">
          <div className="space-y-2">
            <Label htmlFor="phone">Phone</Label>
            <Input
              id="phone"
              type="tel"
              inputMode="tel"
              required
              placeholder="2348012345678"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              autoComplete="tel"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="pin">PIN</Label>
            <PasswordInput
              id="pin"
              inputMode="numeric"
              required
              minLength={4}
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              placeholder="••••"
              autoComplete="current-password"
            />
          </div>

          {error && (
            <Alert variant="destructive">
              <AlertTitle>Sign-in failed</AlertTitle>
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <Button
            type="submit"
            className="w-full"
            size="lg"
            disabled={loading}
            aria-busy={loading}
          >
            {loading ? (
              <>
                <Loader2 className="size-4 animate-spin" aria-hidden />
                Signing in…
              </>
            ) : (
              "Sign in"
            )}
          </Button>
        </form>
      </AuthShell>
    );
  }

  return (
    <div className="mx-auto min-h-dvh w-full max-w-lg bg-background px-4 py-8 text-foreground">
      <div className="mb-6 flex items-center justify-between gap-3">
        <div>
          <p className="font-mono text-[10px] font-semibold tracking-widest text-primary uppercase">
            Point of sale
          </p>
          <h1 className="text-2xl font-semibold tracking-tight">
            Voucher desk
          </h1>
        </div>
        <div className="flex items-center gap-2">
          <ThemeToggle />
          <Button type="button" variant="outline" size="sm" onClick={logout}>
            <LogOut className="size-4" aria-hidden />
            Log out
          </Button>
        </div>
      </div>

      <div className="space-y-5">
        <Card size="sm">
          <CardHeader>
            <CardDescription className="text-xs font-semibold tracking-widest uppercase">
              Wallet balance
            </CardDescription>
            <CardTitle className="font-mono text-3xl font-bold tracking-normal normal-case tabular-nums text-primary">
              {balance != null
                ? (balance / 100).toLocaleString("en-NG", {
                    style: "currency",
                    currency: "NGN",
                    maximumFractionDigits: 0,
                  })
                : "—"}
            </CardTitle>
            <p className="font-mono text-xs text-muted-foreground">
              {balance != null ? `${balance.toLocaleString()} kobo` : ""} ·{" "}
              {agentId ? `${agentId.slice(0, 8)}…` : ""}
            </p>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 normal-case tracking-tight">
              <Ticket className="size-5 text-primary" aria-hidden />
              Issue voucher batch
            </CardTitle>
            <CardDescription>
              Debits wallet balance. Full codes render once.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={issue} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="packageId">Package ID</Label>
                <Input
                  id="packageId"
                  required
                  value={packageId}
                  onChange={(e) => setPackageId(e.target.value)}
                  className="font-mono"
                  placeholder="Package UUID"
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-2">
                  <Label htmlFor="qty">Quantity</Label>
                  <Input
                    id="qty"
                    type="number"
                    min={1}
                    max={500}
                    required
                    value={qty}
                    onChange={(e) => setQty(Number(e.target.value))}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="unit">Unit (kobo)</Label>
                  <Input
                    id="unit"
                    type="number"
                    min={0}
                    required
                    value={unitPrice}
                    onChange={(e) => setUnitPrice(Number(e.target.value))}
                  />
                </div>
              </div>
              <div className="space-y-2">
                <Label htmlFor="batch-max">Devices that can use this code</Label>
                <Input
                  id="batch-max"
                  type="number"
                  min={1}
                  max={10000}
                  required
                  value={maxRedemptions}
                  onChange={(e) => setMaxRedemptions(Number(e.target.value))}
                />
                <p className="text-xs text-muted-foreground">
                  Each device redeems the code once. Used count is
                  redemptions_used.
                </p>
              </div>

              {error && (
                <Alert variant="destructive">
                  <AlertTitle>Issue failed</AlertTitle>
                  <AlertDescription className="break-all text-xs">
                    {error}
                  </AlertDescription>
                </Alert>
              )}

              <Button
                type="submit"
                className="w-full"
                disabled={loading}
                aria-busy={loading}
              >
                {loading ? (
                  <>
                    <Loader2 className="size-4 animate-spin" aria-hidden />
                    Issuing…
                  </>
                ) : (
                  "Issue vouchers"
                )}
              </Button>
            </form>
          </CardContent>
        </Card>

        {codes.length > 0 && (
          <Card className="ring-primary/30">
            <CardHeader>
              <CardTitle className="flex items-center justify-between normal-case tracking-tight">
                <span>Generated vouchers</span>
                <span className="font-mono text-xs tracking-normal text-primary">
                  {codes.length} codes
                </span>
              </CardTitle>
              <CardDescription>
                Save or print immediately — reprints show hints only.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-col gap-2 sm:flex-row">
                <Button
                  type="button"
                  variant="outline"
                  className="flex-1"
                  onClick={downloadPDFGrid}
                >
                  <Printer className="size-4" aria-hidden />
                  Print A4 grid
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  className="flex-1"
                  onClick={blePrint}
                >
                  Thermal BLE
                </Button>
              </div>
              <Separator />
              <pre className="max-h-48 overflow-x-auto border border-border bg-muted/30 p-3 font-mono text-xs leading-relaxed text-muted-foreground">
                {printLines.join("\n")}
              </pre>
            </CardContent>
          </Card>
        )}

        <p className="pt-2 text-center text-xs text-muted-foreground">
          <Link
            href="/"
            className={cn(
              buttonVariants({ variant: "link" }),
              "h-auto p-0 text-muted-foreground",
            )}
          >
            Back to home
          </Link>
        </p>
      </div>
    </div>
  );
}
