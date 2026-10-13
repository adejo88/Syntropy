"use client";

import { useRef, useState } from "react";
import { financialRequestKey, nairaToKobo } from "@/lib/money";
import { Loader2, Plus, Users, Wallet } from "lucide-react";
import { z } from "zod";
import { authFetch, type Agent } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

const agentSchema = z.object({
  name: z.string().min(2, "Agent name must be at least 2 characters"),
  phone: z
    .string()
    .min(10, "Phone number must be at least 10 digits")
    .regex(/^[0-9+]+$/, "Phone number must contain only numbers or +"),
  pin: z
    .string()
    .min(4, "PIN must be at least 4 digits")
    .max(6, "PIN cannot exceed 6 digits"),
  commissionRate: z
    .number()
    .min(0, "Commission rate cannot be negative")
    .max(50, "Max 50% commission"),
});

const formInputStyle =
  "h-10 rounded-none border-0 border-b border-border/60 bg-transparent px-0 text-sm text-foreground placeholder:text-muted-foreground/50 focus-visible:border-b-primary focus-visible:ring-0 focus-visible:ring-offset-0 focus:outline-none shadow-none";

export function CreateAgentSheet({
  token,
  onSuccess,
}: {
  token: string;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [phone, setPhone] = useState("23480");
  const [pin, setPin] = useState("1234");
  const [commissionRate, setCommissionRate] = useState("10");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = agentSchema.safeParse({
      name: name.trim(),
      phone: phone.trim(),
      pin: pin.trim(),
      commissionRate: parseFloat(commissionRate) || 0,
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        name: fieldErrors.name?.[0] || "",
        phone: fieldErrors.phone?.[0] || "",
        pin: fieldErrors.pin?.[0] || "",
        commissionRate: fieldErrors.commissionRate?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const res = await authFetch("/v1/agents", token, {
        method: "POST",
        body: JSON.stringify({
          name: validation.data.name,
          phone: validation.data.phone,
          pin: validation.data.pin,
          commission_rate: validation.data.commissionRate,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(
          body.error?.message ||
            body.message ||
            `Failed to create agent (${res.status})`,
        );
        return;
      }

      setName("");
      setOpen(false);
      onSuccess();
    } catch {
      setApiError("Network error. Could not reach Syntropy API.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger render={<Button size="sm" />}>
        <Plus className="size-4" />
        Add Agent
      </SheetTrigger>
      <SheetContent
        side="right"
        className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto"
      >
        <form
          onSubmit={handleSubmit}
          className="flex flex-col h-full justify-between space-y-6"
        >
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-primary/10 p-2 text-primary">
                  <Users className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    ADD RETAIL AGENT KIOSK
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Create an agent account for selling physical and digital
                    WiFi vouchers.
                  </SheetDescription>
                </div>
              </div>
            </SheetHeader>

            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">
                  {apiError}
                </AlertDescription>
              </Alert>
            )}

            <div className="space-y-6 pt-2">
              <div className="space-y-2">
                <Label
                  htmlFor="agent-name-input"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  AGENT / KIOSK NAME <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="agent-name-input"
                  placeholder="e.g. Funke Cyber Cafe, Gate Kiosk"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Name of the retail location or agent.
                </p>
                {errors.name && (
                  <p className="text-xs text-destructive pt-1">{errors.name}</p>
                )}
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label
                    htmlFor="agent-phone-input"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    PHONE (E.164) <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="agent-phone-input"
                    placeholder="2348012345678"
                    value={phone}
                    onChange={(e) => setPhone(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.phone && (
                    <p className="text-xs text-destructive pt-1">
                      {errors.phone}
                    </p>
                  )}
                </div>

                <div className="space-y-2">
                  <Label
                    htmlFor="agent-pin-input"
                    className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                  >
                    PIN CODE <span className="text-destructive">*</span>
                  </Label>
                  <Input
                    id="agent-pin-input"
                    type="password"
                    maxLength={6}
                    placeholder="1234"
                    value={pin}
                    onChange={(e) => setPin(e.target.value)}
                    className={formInputStyle}
                  />
                  {errors.pin && (
                    <p className="text-xs text-destructive pt-1">
                      {errors.pin}
                    </p>
                  )}
                </div>
              </div>

              <div className="space-y-2">
                <Label
                  htmlFor="agent-comm-input"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  COMMISSION RATE (%)
                </Label>
                <Input
                  id="agent-comm-input"
                  type="number"
                  min="0"
                  max="50"
                  step="0.5"
                  value={commissionRate}
                  onChange={(e) => setCommissionRate(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Percentage commission automatically calculated when agent buys
                  float or sells vouchers.
                </p>
                {errors.commissionRate && (
                  <p className="text-xs text-destructive pt-1">
                    {errors.commissionRate}
                  </p>
                )}
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 w-full pt-6 border-t border-border/40 mt-auto">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              DISCARD
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              {loading ? "SAVING..." : "CREATE AGENT"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}

const topupSchema = z.object({
  amountNaira: z.number().min(100, "Minimum top-up is ₦100"),
  note: z.string().optional(),
});

export function TopupAgentWalletSheet({
  token,
  agent,
  onSuccess,
}: {
  token: string;
  agent: Agent;
  onSuccess: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [amountNaira, setAmountNaira] = useState("5000");
  const request = useRef<{ payload: string; key: string } | null>(null);
  const [fundingMethod, setFundingMethod] = useState("bank");
  const [note, setNote] = useState("");

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiError, setApiError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const validation = topupSchema.safeParse({
      amountNaira: parseFloat(amountNaira) || 0,
      note: note.trim(),
    });

    if (!validation.success) {
      const fieldErrors = validation.error.flatten().fieldErrors;
      setErrors({
        amountNaira: fieldErrors.amountNaira?.[0] || "",
      });
      return;
    }

    setErrors({});
    setApiError(null);
    setLoading(true);

    try {
      const amountKobo = nairaToKobo(amountNaira);
      const body = JSON.stringify({
        amount_kobo: amountKobo,
        funding_method: fundingMethod,
        evidence_reference: note.trim(),
      });
      if (note.trim().length < 3)
        throw new Error("A bank or cash receipt reference is required.");
      request.current = financialRequestKey(request.current, body);
      const idempotencyKey = request.current.key;

      const res = await authFetch(
        `/v1/agents/${agent.id}/wallet/topup`,
        token,
        {
          method: "POST",
          headers: { "Idempotency-Key": idempotencyKey },
          body,
        },
      );

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setApiError(
          body.error?.message ||
            body.message ||
            `Failed to top-up wallet (${res.status})`,
        );
        return;
      }

      request.current = null;
      setNote("");
      setOpen(false);
      onSuccess();
    } catch (e) {
      setApiError(
        e instanceof Error ? e.message : "Network error topping up wallet.",
      );
    } finally {
      setLoading(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger
        render={<Button size="xs" variant="outline" className="h-7 text-xs" />}
      >
        <Wallet className="size-3.5" />
        Top-up Float
      </SheetTrigger>
      <SheetContent
        side="right"
        className="w-full sm:max-w-md flex flex-col justify-between p-8 bg-background border-l border-border overflow-y-auto"
      >
        <form
          onSubmit={handleSubmit}
          className="flex flex-col h-full justify-between space-y-6"
        >
          <div className="space-y-6">
            <SheetHeader className="space-y-2 border-b border-border/40 pb-5 text-left p-0">
              <div className="flex items-center gap-3">
                <div className="rounded-lg bg-indigo-500/10 p-2 text-indigo-500">
                  <Wallet className="size-5" />
                </div>
                <div>
                  <SheetTitle className="text-base font-bold tracking-wider uppercase text-foreground">
                    CREDIT AGENT FLOAT
                  </SheetTitle>
                  <SheetDescription className="text-xs text-muted-foreground">
                    Top-up float capital for{" "}
                    <strong className="text-foreground">{agent.name}</strong> (
                    {agent.phone}).
                  </SheetDescription>
                </div>
              </div>
            </SheetHeader>

            {apiError && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">
                  {apiError}
                </AlertDescription>
              </Alert>
            )}

            <div className="space-y-6 pt-2">
              <div className="space-y-2">
                <Label
                  htmlFor="topup-amount-input"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  FLOAT CREDIT AMOUNT (NGN ₦){" "}
                  <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="topup-amount-input"
                  type="number"
                  min="100"
                  step="500"
                  value={amountNaira}
                  onChange={(e) => setAmountNaira(e.target.value)}
                  className={formInputStyle}
                />
                <p className="text-[11px] text-muted-foreground/80 pt-1">
                  Capital amount credited to agent float wallet with instant
                  ledger entry.
                </p>
                {errors.amountNaira && (
                  <p className="text-xs text-destructive pt-1">
                    {errors.amountNaira}
                  </p>
                )}
              </div>

              <label className="block space-y-2 text-sm">
                Funding received as
                <select
                  className="w-full rounded-md border bg-background p-2"
                  value={fundingMethod}
                  onChange={(e) => setFundingMethod(e.target.value)}
                >
                  <option value="bank">Bank transfer</option>
                  <option value="cash">Cash receipt</option>
                </select>
              </label>
              <div className="space-y-2">
                <Label
                  htmlFor="topup-note-input"
                  className="text-xs font-semibold tracking-wider uppercase text-muted-foreground"
                >
                  NOTE / PAYMENT REFERENCE
                </Label>
                <Input
                  id="topup-note-input"
                  placeholder="e.g. Bank transfer payment received"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  className={formInputStyle}
                />
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3.5 w-full pt-6 border-t border-border/40 mt-auto">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setOpen(false)}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              DISCARD
            </Button>
            <Button
              type="submit"
              disabled={loading}
              className="h-11 w-full font-semibold tracking-wider uppercase text-xs"
            >
              {loading && <Loader2 className="size-4 animate-spin" />}
              {loading ? "SAVING..." : "CREDIT FLOAT"}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
