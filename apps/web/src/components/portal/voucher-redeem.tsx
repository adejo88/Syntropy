"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlertCircle,
  ClipboardPaste,
  KeyRound,
  Loader2,
  Wifi,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { redeemRestoreToken, redeemVoucher } from "@/lib/api";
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

export type VoucherRedeemProps = {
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
  onRestored?: (
    username: string,
    password: string,
    entitlementId: string,
    restoreToken: string,
  ) => void;
};

export function VoucherRedeem({
  slug,
  mac,
  accent = "#18181b",
  onSuccess,
  onRestored,
}: VoucherRedeemProps) {
  const [apiError, setApiError] = useState<string | null>(null);

  // Progressive disclosure for returning users with restore tokens
  const [showRestore, setShowRestore] = useState(false);
  const [restoreCode, setRestoreCode] = useState("");
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [restoreError, setRestoreError] = useState<string | null>(null);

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

  return (
    <Card className="rounded-none border border-border bg-card p-6 shadow-xs space-y-6">
      {/* Title Header */}
      <div className="space-y-1">
        <h2 className="text-base sm:text-lg font-bold tracking-wider uppercase text-foreground">
          Voucher Access
        </h2>
        <p className="text-xs text-muted-foreground">
          Enter your credentials or voucher code to connect.
        </p>
      </div>

      {/* Voucher Form */}
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onValid)} className="space-y-6">
          <FormField
            control={form.control}
            name="code"
            render={({ field }) => (
              <FormItem className="space-y-2">
                <div className="flex items-center justify-between">
                  <FormLabel className="text-[11px] font-bold tracking-widest uppercase text-foreground">
                    Voucher Code
                  </FormLabel>
                  <button
                    type="button"
                    onClick={handlePaste}
                    className="inline-flex items-center gap-1 text-[11px] font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors"
                  >
                    <ClipboardPaste className="size-3" />
                    <span>Paste</span>
                  </button>
                </div>
                <FormControl>
                  <input
                    type="text"
                    autoComplete="off"
                    autoCapitalize="characters"
                    spellCheck={false}
                    placeholder="ENTER VOUCHER CODE"
                    className="h-11 w-full border-0 border-b border-border bg-transparent px-0 py-2.5 text-base md:text-lg font-mono tracking-widest uppercase text-foreground placeholder:text-muted-foreground/60 rounded-none shadow-none focus:border-foreground focus:outline-none focus:ring-0 focus-visible:outline-none focus-visible:ring-0 transition-colors"
                    disabled={form.formState.isSubmitting}
                    {...field}
                    onChange={(e) =>
                      field.onChange(e.target.value.toUpperCase())
                    }
                  />
                </FormControl>
                <FormMessage className="text-[11px] text-destructive" />
              </FormItem>
            )}
          />

          {apiError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-none border border-destructive/30 bg-destructive/5 p-3.5 text-xs font-medium text-destructive"
            >
              <AlertCircle className="size-4 shrink-0 mt-0.5" />
              <span>{apiError}</span>
            </div>
          )}

          {/* Primary Action Button (Default Shadcn Black Theme) */}
          <Button
            type="submit"
            className="h-11 w-full rounded-none bg-primary text-primary-foreground hover:bg-primary/90 text-xs font-bold tracking-widest uppercase flex items-center justify-center gap-2 shadow-xs transition-colors active:translate-y-px"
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
      </Form>

      {/* Progressive Disclosure: Restore Session */}
      <div className="border-t border-border pt-4">
        {!showRestore ? (
          <button
            type="button"
            onClick={() => setShowRestore(true)}
            className="inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors"
          >
            <KeyRound className="size-3" />
            <span>Have an active session? Restore session</span>
          </button>
        ) : (
          <form onSubmit={handleRestoreSubmit} className="space-y-4 pt-1">
            <div className="flex items-center justify-between">
              <label className="text-[11px] font-bold tracking-widest uppercase text-foreground">
                Restore Token or Code
              </label>
              <button
                type="button"
                onClick={() => setShowRestore(false)}
                className="text-[11px] font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground"
              >
                Cancel
              </button>
            </div>

            <input
              type="text"
              value={restoreCode}
              onChange={(e) => setRestoreCode(e.target.value.toUpperCase())}
              placeholder="PASTE RESTORE TOKEN"
              className="h-10 w-full border-0 border-b border-border bg-transparent px-0 py-2 text-sm font-mono tracking-wider uppercase text-foreground placeholder:text-muted-foreground/60 rounded-none shadow-none focus:border-foreground focus:outline-none focus:ring-0 focus-visible:outline-none focus-visible:ring-0 transition-colors"
              disabled={restoreBusy}
            />

            {restoreError && (
              <p className="text-[11px] text-destructive">{restoreError}</p>
            )}

            <Button
              type="submit"
              variant="outline"
              disabled={restoreBusy || !restoreCode.trim()}
              className="h-10 w-full rounded-none text-xs font-bold tracking-widest uppercase border-border bg-card text-foreground hover:bg-muted/60"
            >
              {restoreBusy ? (
                <>
                  <Loader2 className="size-3.5 animate-spin mr-1.5" />
                  <span>Restoring…</span>
                </>
              ) : (
                <span>Restore Session</span>
              )}
            </Button>
          </form>
        )}
      </div>
    </Card>
  );
}
