"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle, CheckCircle2, ClipboardPaste, Loader2, Ticket } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { redeemVoucher } from "@/lib/api";
import { sessionErrorMessage } from "@/lib/session-restore";
import {
  redeemVoucherSchema,
  type RedeemVoucherValues,
} from "@/lib/validation/voucher";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

type VoucherRedeemProps = {
  slug: string;
  mac?: string;
  accent?: string;
  onSuccess: (
    entitlementId: string,
    username?: string,
    password?: string,
    ready?: boolean,
    restored?: boolean,
    restoreToken?: string,
    code?: string,
  ) => void;
};

export function VoucherRedeem({
  slug,
  mac,
  accent = "#00B8A9",
  onSuccess,
}: VoucherRedeemProps) {
  const [apiError, setApiError] = useState<string | null>(null);
  const form = useForm<RedeemVoucherValues>({
    resolver: zodResolver(redeemVoucherSchema),
    defaultValues: { code: "" },
  });

  async function handlePaste() {
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        form.setValue("code", text.trim().toUpperCase());
        toast.success("Code pasted from clipboard");
      }
    } catch {
      toast.error("Clipboard access was not permitted");
    }
  }

  async function onValid(values: RedeemVoucherValues) {
    setApiError(null);
    try {
      const res = await redeemVoucher({
        code: values.code,
        router_slug: slug,
        mac_address: mac || undefined,
      });
      if (!res.entitlement_id) {
        setApiError("Redeem succeeded but no active session was created");
        return;
      }
      onSuccess(
        res.entitlement_id,
        res.username,
        res.password,
        res.ready,
        res.restored,
        res.restore_token,
        values.code,
      );
    } catch (err) {
      const code = (err as Error & { code?: string }).code;
      setApiError(
        sessionErrorMessage(
          code,
          err instanceof Error ? err.message : "Could not redeem this voucher code",
        ),
      );
    }
  }

  return (
    <div className="space-y-4">
      {/* Header Info */}
      <div className="flex items-start gap-3">
        <span
          className="flex size-10 shrink-0 items-center justify-center rounded-xl text-white shadow-xs"
          style={{ backgroundColor: accent }}
        >
          <Ticket className="size-5" />
        </span>
        <div>
          <h3 className="text-base font-extrabold text-slate-900">
            Redeem Wi‑Fi Voucher
          </h3>
          <p className="text-xs text-slate-500 mt-0.5">
            Enter the 10-character code printed on your paper ticket or receipt.
          </p>
        </div>
      </div>

      <Form {...form}>
        <form onSubmit={form.handleSubmit(onValid)} className="space-y-4 pt-1">
          <FormField
            control={form.control}
            name="code"
            render={({ field }) => (
              <FormItem>
                <div className="flex items-center justify-between">
                  <FormLabel className="text-xs font-bold uppercase tracking-wider text-slate-700">
                    Voucher Code
                  </FormLabel>
                  <button
                    type="button"
                    onClick={handlePaste}
                    className="inline-flex items-center gap-1 text-[11px] font-semibold text-slate-500 hover:text-slate-900 transition-colors"
                  >
                    <ClipboardPaste className="size-3" />
                    <span>Paste code</span>
                  </button>
                </div>
                <FormControl>
                  <div className="relative">
                    <Input
                      autoComplete="off"
                      autoCapitalize="characters"
                      spellCheck={false}
                      placeholder="e.g. AB12-CD34"
                      className="h-13 rounded-2xl border-slate-300 bg-slate-50/70 text-center font-mono text-lg font-black tracking-widest text-slate-900 placeholder:text-slate-300 focus-visible:ring-2 focus-visible:bg-white transition-all shadow-xs"
                      disabled={form.formState.isSubmitting}
                      {...field}
                      onChange={(e) => field.onChange(e.target.value.toUpperCase())}
                    />
                  </div>
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          {apiError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-xl border border-red-200 bg-red-50 p-3 text-xs font-medium text-red-800"
            >
              <AlertCircle className="size-4 shrink-0 text-red-600 mt-0.5" />
              <span>{apiError}</span>
            </div>
          )}

          <Button
            type="submit"
            size="lg"
            className="h-12 w-full rounded-xl text-sm font-bold text-white shadow-xs transition-all active:scale-[0.98]"
            style={{ backgroundColor: accent }}
            disabled={form.formState.isSubmitting}
          >
            {form.formState.isSubmitting ? (
              <>
                <Loader2 className="size-4 animate-spin mr-1.5" aria-hidden />
                Activating Internet…
              </>
            ) : (
              <>
                <Ticket className="size-4 mr-1.5" aria-hidden />
                Connect with Voucher
              </>
            )}
          </Button>
        </form>
      </Form>

      {/* Helpful Hint Card */}
      <div className="rounded-xl border border-slate-100 bg-slate-50/70 p-3 text-[11px] leading-relaxed text-slate-500">
        <p className="font-semibold text-slate-700 mb-0.5">Don’t have a voucher?</p>
        Switch to the <strong>“Buy Plan”</strong> tab to pay with Card, Transfer, USSD, or OPay, or ask the attendant at the venue.
      </div>
    </div>
  );
}
