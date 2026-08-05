"use client";

import { useState } from "react";
import { Loader2, Plus, Wallet } from "lucide-react";
import { authFetch, type Agent } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";

export function CreateAgentDialog({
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
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !phone.trim() || !pin) return;

    setLoading(true);
    setError(null);
    try {
      const res = await authFetch("/v1/agents", token, {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          phone: phone.trim(),
          pin: pin.trim(),
          commission_rate: parseFloat(commissionRate) || 10,
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
        return;
      }

      setName("");
      setOpen(false);
      onSuccess();
    } catch {
      setError("Network error. Could not create agent.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger>
        <Button size="sm">
          <Plus className="size-4" />
          Add Agent
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Add POS Voucher Agent</DialogTitle>
            <DialogDescription>
              Create an agent account for selling physical or digital WiFi vouchers.
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="agent-name">Agent / Kiosk Name</Label>
              <Input
                id="agent-name"
                placeholder="e.g. Funke Cyber Cafe, Gate Kiosk"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="agent-phone">Phone Number (E.164)</Label>
                <Input
                  id="agent-phone"
                  placeholder="2348012345678"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  required
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="agent-pin">Agent PIN (4-digit)</Label>
                <Input
                  id="agent-pin"
                  type="password"
                  maxLength={6}
                  placeholder="1234"
                  value={pin}
                  onChange={(e) => setPin(e.target.value)}
                  required
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor="agent-comm">Commission Rate (%)</Label>
              <Input
                id="agent-comm"
                type="number"
                min="0"
                max="50"
                step="0.5"
                value={commissionRate}
                onChange={(e) => setCommissionRate(e.target.value)}
              />
            </div>
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading || !name.trim() || !phone.trim()}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Create Agent
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function TopupAgentWalletDialog({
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
  const [note, setNote] = useState("Monday float credit");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!amountNaira) return;

    setLoading(true);
    setError(null);
    try {
      const amountKobo = Math.round(parseFloat(amountNaira) * 100);
      const idempotencyKey = `topup-${agent.id}-${Date.now()}`;

      const res = await authFetch(`/v1/agents/${agent.id}/wallet/topups`, token, {
        method: "POST",
        headers: {
          "Idempotency-Key": idempotencyKey,
        },
        body: JSON.stringify({
          amount_kobo: amountKobo,
          note: note.trim(),
        }),
      });

      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        setError(body.error?.message || body.message || `Failed (${res.status})`);
        return;
      }

      setOpen(false);
      onSuccess();
    } catch {
      setError("Network error topping up agent wallet.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger>
        <Button size="xs" variant="outline" className="h-7 text-xs">
          <Wallet className="size-3.5" />
          Top-up Float
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Top-up Agent Float Wallet</DialogTitle>
            <DialogDescription>
              Credit float capital for <strong className="text-foreground">{agent.name}</strong> ({agent.phone}).
            </DialogDescription>
          </DialogHeader>

          {error && (
            <Alert variant="destructive" className="my-4">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="topup-amount">Top-up Amount (NGN ₦)</Label>
              <Input
                id="topup-amount"
                type="number"
                min="100"
                step="500"
                value={amountNaira}
                onChange={(e) => setAmountNaira(e.target.value)}
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="topup-note">Note / Reference</Label>
              <Input
                id="topup-note"
                placeholder="e.g. Bank transfer payment received"
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
            </div>
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading || !amountNaira}>
              {loading && <Loader2 className="size-4 animate-spin" />}
              Credit Float
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
