"use client";

import { useState } from "react";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlertCircle,
  ArrowRight,
  ClipboardPaste,
  ChevronDown,
  Loader2,
  Ticket,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
} from "@/components/ui/card";
import { redeemRestoreToken, redeemVoucher } from "@/lib/api";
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
  onPhoneRecover: (phone: string) => Promise<string | null>;
};

function phoneDigits(raw: string): string {
  return raw.replace(/\D/g, "").slice(0, 11);
}

export function VoucherRedeem({
  slug,
  mac,
  accent = "#18181b",
  initialCode,
  buyHref,
  onSuccess,
  onRestored,
  onPhoneRecover,
}: VoucherRedeemProps) {
  const [apiError, setApiError] = useState<string | null>(null);

  // Progressive disclosure: one expando for every "I don't have a code in hand"
  // path — restore token entry and paid-by-phone recovery.
  const [showRecovery, setShowRecovery] = useState(false);
  const [restoreCode, setRestoreCode] = useState("");
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [restoreError, setRestoreError] = useState<string | null>(null);
  const [recoverPhone, setRecoverPhone] = useState("");
  const [recoverBusy, setRecoverBusy] = useState(false);
  const [recoverError, setRecoverError] = useState<string | null>(null);

  const form = useForm<RedeemVoucherValues>({
    resolver: zodResolver(redeemVoucherSchema),
    defaultValues: { code: initialCode ? sanitizeVoucherCode(initialCode) : "" },
  });

  // The field holds the sanitized code; the input renders it grouped exactly
  // like the printed card, so paper and screen read the same.
  const code = form.watch("code");

  async function handlePaste() {
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        form.setValue("code", sanitizeVoucherCode(text));
        toast.success("Code pasted from clipboard");
      }
    } catch {
      toast.error("Clipboard access was not permitted");
    }
  }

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

  async function handleRestoreSubmit(e?: React.FormEvent) {
    if (e) e.preventDefault();
    if (!restoreCode.trim()) return;
    setRestoreError(null);
    setRestoreBusy(true);
    try {
      const res = await redeemRestoreToken({
        token: restoreCode.trim(),
        mac_address: mac || undefined,
      });
      const user = res.hotspot_login?.username;
      const pass = res.hotspot_login?.password;
      if (!user || !pass) {
        setRestoreError(
          "Session found but credentials are not available. Enter your voucher code instead.",
        );
        return;
      }
      if (onRestored) {
        onRestored(user, pass, res.entitlement_id, restoreCode.trim());
      } else {
        onSuccess(
          res.entitlement_id,
          user,
          pass,
          true,
          true,
          restoreCode.trim(),
        );
      }
    } catch (e) {
      const code = (e as Error & { code?: string }).code;
      setRestoreError(
        sessionErrorMessage(code, e instanceof Error ? e.message : undefined),
      );
    } finally {
      setRestoreBusy(false);
    }
  }

  async function handlePhoneRecover(e?: React.FormEvent) {
    if (e) e.preventDefault();
    const digits = phoneDigits(recoverPhone);
    if (digits.length !== 11 || !digits.startsWith("0")) {
      setRecoverError("Enter the 11-digit phone number you paid with.");
      return;
    }
    setRecoverBusy(true);
    setRecoverError(null);
    const message = await onPhoneRecover(digits);
    setRecoverBusy(false);
    if (message) setRecoverError(message);
  }

  return (
    <Card className="rounded-none border border-border bg-card p-6 shadow-xs space-y-6">
      <CardContent className="p-0 space-y-6">
        {/* Title Header */}
        <div className="space-y-1">
          <h2 className="text-base sm:text-lg font-bold tracking-wider uppercase text-foreground">
            Voucher access
          </h2>
          <p className="text-sm text-muted-foreground">
            Enter the code from your ticket to get on the Wi‑Fi.
          </p>
        </div>

        {!mac && (
          <div className="rounded-none border border-border bg-muted/40 p-3 text-xs text-muted-foreground flex items-center gap-2">
            <Wifi className="size-4 shrink-0 text-foreground" aria-hidden />
            <span>Ensure you are connected to the Wi‑Fi network before redeeming.</span>
          </div>
        )}

        {/* Voucher Form — the one task on this screen */}
        <form onSubmit={form.handleSubmit(onValid)} className="space-y-5">
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <label
                htmlFor="voucher-code"
                className="text-xs font-bold tracking-widest uppercase text-foreground"
              >
                Voucher code
              </label>
              <button
                type="button"
                onClick={handlePaste}
                className="inline-flex min-h-11 items-center gap-1 px-1 text-xs font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors"
              >
                <ClipboardPaste className="size-3.5" />
                <span>Paste</span>
              </button>
            </div>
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
              aria-describedby={apiError ? "voucher-error" : "voucher-code-hint"}
              disabled={form.formState.isSubmitting}
              value={groupVoucherCode(code ?? "")}
              onChange={(e) =>
                form.setValue("code", normalizeVoucherCode(e.target.value), {
                  shouldDirty: true,
                })
              }
              className={cn(
                "h-16 w-full rounded-none border-2 bg-muted/30 px-3 text-center font-mono text-2xl sm:text-3xl font-bold uppercase tracking-[0.18em] text-foreground placeholder:font-bold placeholder:text-muted-foreground/40 shadow-none outline-none transition-colors disabled:opacity-60",
                apiError
                  ? "border-destructive/60"
                  : "border-border hover:border-muted-foreground/50 focus:border-foreground",
              )}
            />
            <p id="voucher-code-hint" className="text-xs text-muted-foreground">
              Dashes are just for reading — type them or not.
            </p>
            {form.formState.errors.code && (
              <p className="text-[13px] font-medium text-destructive">
                {form.formState.errors.code.message}
              </p>
            )}
          </div>

          {apiError && (
            <div
              id="voucher-error"
              role="alert"
              className="flex items-start gap-2.5 rounded-none border border-destructive/30 bg-destructive/5 p-3.5 text-[13px] font-medium text-destructive"
            >
              <AlertCircle className="size-4 shrink-0 mt-0.5" aria-hidden />
              <span>{apiError}</span>
            </div>
          )}

          <Button
            type="submit"
            className="h-14 w-full rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-sm font-bold tracking-widest uppercase flex items-center justify-center gap-2 shadow-xs transition-colors active:translate-y-px"
            disabled={form.formState.isSubmitting}
          >
            {form.formState.isSubmitting ? (
              <>
                <Loader2 className="size-4 animate-spin" aria-hidden />
                <span>Connecting…</span>
              </>
            ) : (
              <>
                <Wifi className="size-4" aria-hidden />
                <span>Connect to Wi‑Fi</span>
              </>
            )}
          </Button>
        </form>

        {buyHref && (
          <div className="space-y-1.5">
            <p className="text-[13px] text-muted-foreground">
              No ticket at the counter?
            </p>
            <Link
              href={buyHref}
              onClick={() => trackPortalEvent("nav_to_buy", { slug })}
              className="flex h-12 w-full items-center justify-center gap-2 rounded-none border border-border bg-card text-sm font-bold uppercase tracking-widest text-foreground shadow-2xs transition-colors hover:bg-muted/50"
            >
              <Ticket className="size-4" aria-hidden />
              <span>Buy a Wi‑Fi plan</span>
              <ArrowRight className="size-4" aria-hidden />
            </Link>
          </div>
        )}

        {/* Progressive disclosure: returning-user recovery paths */}
        <div className="border-t border-border pt-4">
          {!showRecovery ? (
            <button
              type="button"
              onClick={() => setShowRecovery(true)}
              aria-expanded={false}
              className="inline-flex min-h-11 items-center gap-1.5 text-sm font-semibold text-muted-foreground hover:text-foreground transition-colors"
            >
              <ChevronDown className="size-4" aria-hidden />
              <span>No code? Enter a phone number instead</span>
            </button>
          ) : (
            <div className="space-y-5 pt-1">
              <button
                type="button"
                onClick={() => setShowRecovery(false)}
                aria-expanded
                className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground"
              >
                <ChevronDown className="size-3.5 rotate-180" aria-hidden />
                <span>Hide recovery options</span>
              </button>

              {/* Already paid by phone */}
              <form onSubmit={handlePhoneRecover} className="space-y-3">
                <label
                  htmlFor="recover-phone"
                  className="block text-xs font-bold tracking-widest uppercase text-foreground"
                >
                  Phone number you paid with
                </label>
                <input
                  id="recover-phone"
                  type="tel"
                  inputMode="numeric"
                  autoComplete="tel-national"
                  maxLength={11}
                  placeholder="08012345678"
                  value={recoverPhone}
                  onChange={(e) => {
                    setRecoverPhone(phoneDigits(e.target.value));
                    setRecoverError(null);
                  }}
                  disabled={recoverBusy}
                  className="h-12 w-full border-0 border-b border-border bg-transparent px-0 py-2.5 text-base font-mono tracking-widest text-foreground placeholder:text-muted-foreground/60 rounded-none shadow-none focus:border-foreground focus:outline-none"
                />
                {recoverError && (
                  <p role="alert" className="text-[13px] font-medium text-destructive">
                    {recoverError}
                  </p>
                )}
                <Button
                  type="submit"
                  variant="outline"
                  disabled={recoverBusy}
                  className={cn(
                    "h-11 w-full rounded-none text-xs font-bold tracking-widest uppercase border-border bg-card text-foreground hover:bg-muted/60",
                  )}
                >
                  {recoverBusy ? (
                    <>
                      <Loader2 className="size-3.5 animate-spin mr-1.5" />
                      <span>Checking payment…</span>
                    </>
                  ) : (
                    <span>Already paid? Connect this phone</span>
                  )}
                </Button>
              </form>

              {/* Restore token */}
              <form onSubmit={handleRestoreSubmit} className="space-y-3">
                <label
                  htmlFor="restore-code"
                  className="block text-xs font-bold tracking-widest uppercase text-foreground"
                >
                  Session code
                </label>
                <input
                  id="restore-code"
                  type="text"
                  value={restoreCode}
                  onChange={(e) => {
                    setRestoreCode(e.target.value.toUpperCase());
                    setRestoreError(null);
                  }}
                  placeholder="PASTE SESSION CODE"
                  className="h-11 w-full border-0 border-b border-border bg-transparent px-0 py-2 text-base font-mono tracking-wider uppercase text-foreground placeholder:text-muted-foreground/60 rounded-none shadow-none focus:border-foreground focus:outline-none focus:ring-0 focus-visible:outline-none focus-visible:ring-0 transition-colors"
                  disabled={restoreBusy}
                />
                {restoreError && (
                  <p role="alert" className="text-[13px] text-destructive">
                    {restoreError}
                  </p>
                )}
                <Button
                  type="submit"
                  variant="outline"
                  disabled={restoreBusy || !restoreCode.trim()}
                  className="h-11 w-full rounded-none text-xs font-bold tracking-widest uppercase border-border bg-card text-foreground hover:bg-muted/60"
                >
                  {restoreBusy ? (
                    <>
                      <Loader2 className="size-3.5 animate-spin mr-1.5" />
                      <span>Restoring…</span>
                    </>
                  ) : (
                    <span>Restore session</span>
                  )}
                </Button>
              </form>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
