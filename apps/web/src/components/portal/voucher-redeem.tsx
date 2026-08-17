"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2, Ticket } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { redeemVoucher } from "@/lib/api";
import {
  redeemVoucherSchema,
  type RedeemVoucherValues,
} from "@/lib/validation/voucher";
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

type VoucherRedeemProps = {
  slug: string;
  accent?: string;
  onSuccess: (
    entitlementId: string,
    username?: string,
    password?: string,
  ) => void;
};

export function VoucherRedeem({
  slug,
  accent = "#0f766e",
  onSuccess,
}: VoucherRedeemProps) {
  const [apiError, setApiError] = useState<string | null>(null);
  const form = useForm<RedeemVoucherValues>({
    resolver: zodResolver(redeemVoucherSchema),
    defaultValues: { code: "" },
  });

  async function onValid(values: RedeemVoucherValues) {
    setApiError(null);
    try {
      const res = await redeemVoucher({
        code: values.code,
        router_slug: slug,
      });
      if (!res.entitlement_id) {
        setApiError("Redeem succeeded but no access was created");
        return;
      }
      onSuccess(res.entitlement_id, res.username, res.password);
    } catch (err) {
      setApiError(
        err instanceof Error ? err.message : "Could not redeem voucher",
      );
    }
  }

  return (
    <Form {...form}>
    <form onSubmit={form.handleSubmit(onValid)} className="space-y-4">
      <FormField
        control={form.control}
        name="code"
        render={({ field }) => (
          <FormItem>
            <FormLabel className="text-sm font-semibold text-zinc-800">
              Voucher code
            </FormLabel>
            <FormControl>
              <Input
                autoComplete="off"
                autoCapitalize="characters"
                spellCheck={false}
                placeholder="XXXXX-XXXXX"
                className="h-12 rounded-lg border-zinc-300 bg-white text-center font-mono text-base tracking-widest text-zinc-900 placeholder:text-zinc-400"
                disabled={form.formState.isSubmitting}
                {...field}
                onChange={(e) => field.onChange(e.target.value.toUpperCase())}
              />
            </FormControl>
            <FormDescription className="text-xs text-zinc-500">
              Codes are on the paper or thermal voucher from your agent.
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      {apiError && (
        <p
          role="alert"
          className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800"
        >
          {apiError}
        </p>
      )}

      <Button
        type="submit"
        size="lg"
        className="h-12 w-full rounded-lg text-base font-semibold text-white"
        style={{ backgroundColor: accent }}
        disabled={form.formState.isSubmitting}
      >
        {form.formState.isSubmitting ? (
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
    </Form>
  );
}
