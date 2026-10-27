"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlertCircle,
  Loader2,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { isDefaultOrDarkAccent } from "@/components/portal/portal-chrome";
import { redeemVoucher } from "@/lib/api";
import { sessionErrorMessage } from "@/lib/session-restore";
import {
  applyVoucherAliases,
  containsAmbiguousChars,
  groupVoucherCode,
  normalizeVoucherCode,
  sanitizeVoucherCode,
} from "@/lib/voucher-code";
import { trackPortalEvent } from "@/lib/portal-telemetry";
import {
  redeemVoucherSchema,
  type RedeemVoucherValues,
} from "@/lib/validation/voucher";
import { cn } from "@/lib/utils";

export type VoucherRedeemProps = {
  slug: string;
  mac?: string;
  accent?: string;
  /** Prefilled from ?code= (QR on paper vouchers). Visible, never auto-submitted. */
  initialCode?: string;
  /** Secondary nav target. Hide entirely when online payment is off. */
  buyHref?: string | null;
  /** In-place switcher to the Data Plans tab */
  onBuyClick?: () => void;
  onSuccess: (
    entitlementId: string,
    username?: string,
    password?: string,
    ready?: boolean,
    restored?: boolean,
    restoreToken?: string,
    code?: string,
  ) => void;
  onRestored?: (
    username: string,
    password: string,
    entitlementId: string,
    restoreToken: string,
  ) => void;
  /** "Already paid? Connect this phone" — owned by the page (sets access/error). */
  onPhoneRecover?: (phone: string) => Promise<string | null>;
};

export function VoucherRedeem({
  slug,
  mac,
  accent,
  initialCode,
  buyHref,
  onBuyClick,
  onSuccess,
}: VoucherRedeemProps) {
  const [apiError, setApiError] = useState<string | null>(null);

  const form = useForm<RedeemVoucherValues>({
    resolver: zodResolver(redeemVoucherSchema),
    defaultValues: { code: initialCode ? sanitizeVoucherCode(initialCode) : "" },
  });

  const code = form.watch("code");

  async function onValid(values: RedeemVoucherValues) {
    setApiError(null);
    const sanitized = values.code;
    trackPortalEvent("redeem_attempt", {
      slug,
      code_length: sanitized.length,
      ambiguous: containsAmbiguousChars(sanitized),
      via_qr: Boolean(initialCode),
    });
    try {
      const res = await redeemVoucher({
        code: sanitized,
        router_slug: slug,
        mac_address: mac || undefined,
      });
      if (!res.entitlement_id) {
        setApiError("Redeem succeeded but no active session was created");
        return;
      }
      trackPortalEvent("redeem_success", { slug, ready: res.ready ?? false });
      onSuccess(
        res.entitlement_id,
        res.username,
        res.password,
        res.ready,
        res.restored,
        res.restore_token,
        sanitized,
      );
    } catch (err) {
      const code = (err as Error & { code?: string }).code;
      // Handwritten crockford codes: retry once with O→0 I→1 L→1 U→V aliases.
      // Raw-first keeps special (non-crockford) codes containing those
      // letters redeemable.
      if (code === "VOUCHER_NOT_FOUND" && containsAmbiguousChars(sanitized)) {
        const { code: aliased, aliasFixes } =
          applyVoucherAliases(sanitized);
        if (aliasFixes > 0 && aliased !== sanitized) {
          try {
            const res = await redeemVoucher({
              code: aliased,
              router_slug: slug,
              mac_address: mac || undefined,
            });
            if (res.entitlement_id) {
              trackPortalEvent("redeem_success", {
                slug,
                alias_fixed_count: aliasFixes,
                ready: res.ready ?? false,
              });
              onSuccess(
                res.entitlement_id,
                res.username,
                res.password,
                res.ready,
                res.restored,
                res.restore_token,
                aliased,
              );
              return;
            }
          } catch {
            /* fall through to the original error copy */
          }
        }
      }
      setApiError(
        sessionErrorMessage(
          code,
          err instanceof Error ? err.message : "Could not redeem this voucher code",
        ),
      );
    }
  }

  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));

  return (
    <div className="w-full">
      {/* Voucher Form — the single focused task */}
      <form onSubmit={form.handleSubmit(onValid)} className="w-full space-y-6">
        <div className="space-y-2.5 text-center">
          <label
            htmlFor="voucher-code"
            className="block text-xs font-semibold uppercase tracking-wider text-muted-foreground/80"
          >
            Voucher code
          </label>

          <input
            id="voucher-code"
            type="text"
            autoComplete="off"
            autoCorrect="off"
            autoCapitalize="characters"
            spellCheck={false}
            enterKeyHint="go"
            inputMode="text"
            autoFocus={!initialCode}
            maxLength={32}
            placeholder="ABCDE-FGHIJ"
            aria-invalid={Boolean(apiError)}
            aria-describedby={apiError ? "voucher-error" : undefined}
            disabled={form.formState.isSubmitting}
            value={groupVoucherCode(code ?? "")}
            onChange={(e) =>
              form.setValue("code", normalizeVoucherCode(e.target.value), {
                shouldDirty: true,
              })
            }
            className={cn(
              "h-14 w-full rounded-none border border-border bg-card/60 px-4 text-center font-mono text-2xl sm:text-3xl font-bold tracking-[0.25em] uppercase text-foreground placeholder:font-bold placeholder:text-muted-foreground/30 placeholder:tracking-[0.25em] shadow-none outline-none transition-all disabled:opacity-60",
              apiError
                ? "ring-2 ring-destructive/50 border-destructive bg-destructive/5"
                : "focus:border-primary focus:ring-1 focus:ring-primary",
            )}
          />

          {form.formState.errors.code && (
            <p className="text-xs font-mono font-medium text-destructive text-center pt-1">
              {form.formState.errors.code.message}
            </p>
          )}
        </div>

        {apiError && (
          <div
            id="voucher-error"
            role="alert"
            className="flex items-start gap-2.5 rounded-none bg-destructive/10 border border-destructive/20 p-3.5 text-xs font-mono font-medium text-destructive"
          >
            <AlertCircle className="size-4 shrink-0 mt-0.5" aria-hidden />
            <span>{apiError}</span>
          </div>
        )}

        {/* Action Cluster - Tactile, ergonomic touch targets */}
        <div className="space-y-3 pt-1">
          <Button
            type="submit"
            size="lg"
            className={cn(
              "w-full h-11 cursor-pointer gap-2.5 rounded-none font-mono text-xs uppercase tracking-wider font-bold shadow-none",
              !isCustomAccent &&
                "bg-primary text-primary-foreground hover:bg-primary/90",
            )}
            style={isCustomAccent ? { backgroundColor: accent, color: "#ffffff" } : undefined}
            disabled={form.formState.isSubmitting}
          >
            {form.formState.isSubmitting ? (
              <>
                <Loader2 className="size-4 animate-spin" aria-hidden />
                <span>Connecting…</span>
              </>
            ) : (
              <span>Connect to Wi‑Fi</span>
            )}
          </Button>
        </div>
      </form>
    </div>
  );
}
