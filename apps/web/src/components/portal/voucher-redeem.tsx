"use client";

import { useState } from "react";
import { Loader2, Ticket } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { redeemVoucher } from "@/lib/api";

type VoucherRedeemProps = {
  slug: string;
  accent?: string;
  onSuccess: (entitlementId: string) => void;
};

export function VoucherRedeem({
  slug,
  accent = "#0f766e",
  onSuccess,
}: VoucherRedeemProps) {
  const [code, setCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const trimmed = code.trim().replace(/\s+/g, "");
    if (!trimmed) {
      setError("Enter your voucher code");
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const res = await redeemVoucher({ code: trimmed, router_slug: slug });
      if (!res.entitlement_id) {
        setError("Redeem succeeded but no access was created");
        return;
      }
      onSuccess(res.entitlement_id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not redeem voucher");
    } finally {
      setLoading(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor="voucher" className="text-sm font-semibold text-zinc-800">
          Voucher code
        </Label>
        <Input
          id="voucher"
          name="voucher"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          placeholder="XXXX-XXXX-XXXX"
          value={code}
          onChange={(e) => setCode(e.target.value.toUpperCase())}
          className="h-12 rounded-lg border-zinc-300 bg-white text-center font-mono text-base tracking-widest text-zinc-900 placeholder:text-zinc-400"
          disabled={loading}
        />
        <p className="text-xs text-zinc-500">
          Codes are on the paper or thermal voucher from your agent.
        </p>
      </div>

      {error && (
        <p
          role="alert"
          className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800"
        >
          {error}
        </p>
      )}

      <Button
        type="submit"
        size="lg"
        className="h-12 w-full rounded-lg text-base font-semibold text-white"
        style={{ backgroundColor: accent }}
        disabled={loading}
      >
        {loading ? (
          <>
            <Loader2 className="size-4 animate-spin" aria-hidden />
            Redeeming…
          </>
        ) : (
          <>
            <Ticket className="size-4" aria-hidden />
            Redeem voucher
          </>
        )}
      </Button>
    </form>
  );
}
