"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Loader2 } from "lucide-react";
import { formatNaira } from "@/lib/api";
import { cancelRenewal, loadBilling, startCheckout } from "@/lib/billing-client";
import {
  canManageBilling,
  cancelRenewalCopy,
  checkoutDialog,
  checkoutPollOutcome,
  invoiceLabel,
  isCheckoutReturn,
  paymentConfirmedCopy,
  paymentPendingCopy,
  paymentSettled,
  pendingCheckoutMessage,
  planAction,
  planButtonLabel,
  planPrice,
  planTitle,
  showCheckout,
  statusSummary,
  usageNote,
  type BillingPlan,
  type BillingView,
} from "@/lib/billing";
import { getTokenClaims } from "@/components/admin/use-admin-session";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { cn } from "@/lib/utils";
import { SettingsSection, SettingsLoadState } from "./settings-section";
import { useSettingsResource } from "./use-settings-resource";

function formatWhen(value: string | null): string | null {
  if (!value) return null;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return null;
  return date.toLocaleString([], {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

export function BillingPanel({ token }: { token: string }) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { data, setData, loading, error, reload } = useSettingsResource(
    token,
    loadBilling,
  );
  const role = getTokenClaims(token)?.role;
  const returned = isCheckoutReturn(params.toString());
  const settled = Boolean(data && paymentSettled(data));
  const [confirming, setConfirming] = useState(returned);
  const [notice, setNotice] = useState<string | null>(null);
  const clearReturn = useCallback(() => {
    if (!isCheckoutReturn(params.toString())) return;
    const next = new URLSearchParams(params.toString());
    next.delete("checkout");
    const query = next.toString();
    router.replace(query ? `${pathname}?${query}` : pathname, { scroll: false });
  }, [params, pathname, router]);
  const clearReturnRef = useRef(clearReturn);
  useEffect(() => {
    clearReturnRef.current = clearReturn;
  }, [clearReturn]);

  useEffect(() => {
    if (!confirming) return;
    let attempts = 0;
    let stopped = false;
    let timer = 0;
    const controller = new AbortController();
    const finishTimeout = () => {
      stopped = true;
      setConfirming(false);
      setNotice((current) => current ?? paymentPendingCopy);
    };
    const poll = () => {
      if (stopped) return;
      attempts += 1;
      void loadBilling(token, controller.signal)
        .then((next) => {
          if (stopped || controller.signal.aborted) return;
          let alreadySettled = false;
          setData((current) => {
            if (current && paymentSettled(current)) {
              alreadySettled = true;
              return current;
            }
            return next;
          });
          const outcome = checkoutPollOutcome(
            alreadySettled || paymentSettled(next),
            attempts,
          );
          if (outcome === "paid") {
            stopped = true;
            setConfirming(false);
            setNotice(paymentConfirmedCopy);
            clearReturnRef.current();
            return;
          }
          if (outcome === "timeout") {
            finishTimeout();
            return;
          }
          timer = window.setTimeout(poll, 2000);
        })
        .catch(() => {
          if (stopped || controller.signal.aborted) return;
          if (checkoutPollOutcome(false, attempts) === "timeout") {
            finishTimeout();
            return;
          }
          timer = window.setTimeout(poll, 2000);
        });
    };
    poll();
    return () => {
      stopped = true;
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [confirming, setData, token]);

  const statusNotice =
    notice ?? (returned && settled ? paymentConfirmedCopy : null);

  return (
    <SettingsSection
      title="Billing"
      description="The Syntropy plan for this company. Guest voucher payments stay on your own merchant account."
    >
      <SettingsLoadState
        loading={loading}
        error={error}
        retry={() => void reload()}
      />
      {data && !loading && !error && (
        <BillingBody
          token={token}
          view={data}
          role={role}
          confirming={confirming && !settled && !notice}
          notice={statusNotice}
          onChange={setData}
        />
      )}
    </SettingsSection>
  );
}

function BillingBody({
  token,
  view,
  role,
  confirming,
  notice,
  onChange,
}: {
  token: string;
  view: BillingView;
  role: string | undefined;
  confirming: boolean;
  notice: string | null;
  onChange: (view: BillingView) => void;
}) {
  const manage = canManageBilling(role, view.can_manage);
  const summary = statusSummary(view);
  const warning = usageNote(view);
  const checkout = showCheckout(view);
  const [choice, setChoice] = useState<BillingPlan | null>(null);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [acting, setActing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const action = choice ? planAction(view, choice) : "subscribe";
  const price = choice ? planPrice(choice.amount_kobo) : null;
  const dialog =
    choice && action !== "current" && price
      ? checkoutDialog({
          kind: action,
          name: planTitle(choice.code),
          price,
          samePlan: view.subscription.plan?.code === choice.code,
        })
      : null;

  const pay = async (plan: BillingPlan) => {
    setActing(true);
    setError(null);
    try {
      const started = await startCheckout(token, plan.code);
      if (!started.authorization_url) {
        throw new Error("Checkout did not return a payment page.");
      }
      window.location.assign(started.authorization_url);
    } catch (err) {
      setActing(false);
      setError(err instanceof Error ? err.message : "Could not start checkout.");
    }
  };

  const cancel = async () => {
    setActing(true);
    setError(null);
    try {
      await cancelRenewal(token);
      onChange(await loadBilling(token));
      setCancelOpen(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not cancel renewal.");
    } finally {
      setActing(false);
    }
  };

  const paid =
    view.subscription.billing_source === "paystack" &&
    (view.subscription.status === "active" ||
      view.subscription.status === "trialing") &&
    !view.subscription.cancel_at_period_end;
  const renewal = formatWhen(view.subscription.current_period_end);
  const currentPrice = planPrice(view.subscription.plan?.amount_kobo ?? null);

  return (
    <div className="space-y-8">
      {confirming && checkout && (
        <p role="status" className="flex items-center gap-2 border p-4 text-sm">
          <Loader2 className="size-4 animate-spin" aria-hidden="true" />
          Confirming payment. This page updates when the charge is recorded.
        </p>
      )}
      {notice && (
        <p role="status" className="border p-4 text-sm">
          {notice}
        </p>
      )}
      {error && (
        <p
          role="alert"
          className="border border-destructive/40 p-4 text-sm text-destructive"
        >
          {error}
        </p>
      )}
      {!confirming && view.pending_checkout && checkout && (
        <p role="status" className="border p-4 text-sm">
          {pendingCheckoutMessage(view.pending_checkout.plan_code)}
        </p>
      )}

      <section
        className="grid gap-6 border p-5 md:grid-cols-2"
        aria-labelledby="billing-status"
      >
        <div className="space-y-3">
          <p className="text-xs font-medium text-muted-foreground">
            Current plan
          </p>
          <h3
            id="billing-status"
            className="font-heading text-xl font-semibold tracking-wider uppercase"
          >
            {summary.title}
          </h3>
          <p className="text-sm leading-relaxed text-muted-foreground">
            {summary.body}
          </p>
          <dl className="space-y-2 pt-2 text-sm">
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">Plan</dt>
              <dd>
                {planTitle(
                  view.subscription.plan?.code ??
                    view.subscription.billing_source,
                ) || "No plan selected"}
              </dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">Status</dt>
              <dd className="capitalize">{view.subscription.status}</dd>
            </div>
            {currentPrice ? (
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">Price</dt>
                <dd className="font-mono">{currentPrice}</dd>
              </div>
            ) : (
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">Price</dt>
                <dd>Not listed</dd>
              </div>
            )}
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">Billing</dt>
              <dd>
                {view.subscription.billing_source === "operator"
                  ? "Arranged with Syntropy"
                  : view.subscription.billing_source}
              </dd>
            </div>
            {renewal && (
              <div className="flex justify-between gap-4">
                <dt className="text-muted-foreground">Renews</dt>
                <dd>{renewal}</dd>
              </div>
            )}
          </dl>
          {manage && paid && checkout && (
            <Button
              type="button"
              variant="outline"
              size="lg"
              onClick={() => setCancelOpen(true)}
            >
              Cancel renewal
            </Button>
          )}
        </div>
        <UsageMeters view={view} warning={warning} />
      </section>

      {!checkout && (
        <section
          className="space-y-3 border p-5"
          aria-labelledby="billing-change"
        >
          <h3
            id="billing-change"
            className="font-heading text-lg font-semibold tracking-wider uppercase"
          >
            Change plan
          </h3>
          <p className="text-sm leading-relaxed text-muted-foreground">
            Plan changes are arranged with Syntropy. Card checkout is not open
            on this server, and listed plans do not have public prices. Your
            current access stays as it is.
          </p>
          <p className="text-sm font-medium">Contact us to change plan</p>
          <p className="text-sm text-muted-foreground">
            Message your Syntropy contact and tell them the company and the
            plan you need. An administrator will apply the change.
          </p>
        </section>
      )}

      {checkout && (
        <section className="space-y-4" aria-labelledby="billing-plans">
          <h3
            id="billing-plans"
            className="font-heading text-lg font-semibold tracking-wider uppercase"
          >
            Plans
          </h3>
          <div className="grid gap-4 md:grid-cols-2">
            {view.plans.map((plan) => {
              const kind = planAction(view, plan);
              const current = kind === "current";
              const listed = planPrice(plan.amount_kobo);
              return (
                <article
                  key={plan.id}
                  aria-current={current ? "true" : undefined}
                  className={cn(
                    "flex flex-col border p-5",
                    current && "border-foreground",
                  )}
                >
                  <h4 className="text-lg font-semibold">
                    {planTitle(plan.code)}
                  </h4>
                  {listed && plan.amount_kobo != null ? (
                    <>
                      <p className="mt-1 font-mono text-2xl">
                        {formatNaira(plan.amount_kobo)}
                      </p>
                      <p className="text-sm text-muted-foreground">per month</p>
                    </>
                  ) : (
                    <p className="mt-1 text-sm text-muted-foreground">
                      Price not listed
                    </p>
                  )}
                  <ul className="mt-4 space-y-1 text-sm">
                    <li>
                      {plan.max_sites}{" "}
                      {plan.max_sites === 1 ? "site" : "sites"}
                    </li>
                    <li>{plan.max_routers} routers</li>
                    <li>Guest payments stay on your merchant account</li>
                  </ul>
                  <Button
                    type="button"
                    size="lg"
                    className="mt-5"
                    variant={current ? "outline" : "default"}
                    disabled={!manage || !listed || current || acting}
                    onClick={() => setChoice(plan)}
                  >
                    {planButtonLabel(view, plan)}
                  </Button>
                </article>
              );
            })}
          </div>
          {view.plans.length === 0 && (
            <p className="text-sm text-muted-foreground">
              No plans are on sale.
            </p>
          )}
        </section>
      )}

      {view.invoices.length > 0 && (
        <section className="space-y-3" aria-labelledby="billing-invoices">
          <h3
            id="billing-invoices"
            className="font-heading text-lg font-semibold tracking-wider uppercase"
          >
            Invoices
          </h3>
          <div className="overflow-x-auto border">
            <table className="w-full text-sm">
              <caption className="sr-only">Syntropy platform invoices</caption>
              <thead className="border-b text-left text-muted-foreground">
                <tr>
                  <th scope="col" className="px-3 py-2 font-medium">
                    When
                  </th>
                  <th scope="col" className="px-3 py-2 font-medium">
                    Amount
                  </th>
                  <th scope="col" className="px-3 py-2 font-medium">
                    Status
                  </th>
                </tr>
              </thead>
              <tbody>
                {view.invoices.map((invoice) => (
                  <tr key={invoice.id} className="border-b last:border-0">
                    <td className="px-3 py-2">
                      {formatWhen(invoice.paid_at ?? invoice.created_at) ??
                        "Not scheduled"}
                    </td>
                    <td className="px-3 py-2 font-mono">
                      {formatNaira(invoice.amount_kobo)}
                    </td>
                    <td className="px-3 py-2">
                      {invoiceLabel(invoice.status)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      <Dialog
        open={choice != null}
        onOpenChange={(open) => !open && !acting && setChoice(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{dialog?.title ?? "Plan"}</DialogTitle>
            <DialogDescription>{dialog?.body ?? ""}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              size="lg"
              disabled={acting}
              onClick={() => setChoice(null)}
            >
              {dialog?.dismiss ?? "Not now"}
            </Button>
            <Button
              type="button"
              size="lg"
              disabled={acting || !choice}
              onClick={() => choice && void pay(choice)}
            >
              {acting ? "Opening checkout…" : "Continue"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={cancelOpen}
        onOpenChange={(open) => !acting && setCancelOpen(open)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Cancel renewal</DialogTitle>
            <DialogDescription>{cancelRenewalCopy(renewal)}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              size="lg"
              disabled={acting}
              onClick={() => setCancelOpen(false)}
            >
              Keep renewal
            </Button>
            <Button
              type="button"
              size="lg"
              disabled={acting}
              onClick={() => void cancel()}
            >
              {acting ? "Cancelling…" : "Cancel renewal"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function UsageMeters({
  view,
  warning,
}: {
  view: BillingView;
  warning: string | null;
}) {
  const plan = view.subscription.plan;
  return (
    <div className="space-y-4">
      <p className="text-xs font-medium text-muted-foreground">
        Usage against this plan
      </p>
      <Meter
        label="Sites"
        used={view.usage.sites}
        max={plan?.max_sites ?? null}
      />
      <Meter
        label="Routers"
        used={view.usage.routers}
        max={plan?.max_routers ?? null}
      />
      {!plan && (
        <p className="text-sm text-muted-foreground">
          No plan limits are on file for this company yet.
        </p>
      )}
      {warning && <p className="text-sm text-destructive">{warning}</p>}
    </div>
  );
}

function Meter({
  label,
  used,
  max,
}: {
  label: string;
  used: number;
  max: number | null;
}) {
  const over = max != null && used > max;
  const width =
    max && max > 0 ? Math.min(100, Math.round((used / max) * 100)) : 0;
  return (
    <div className="space-y-1">
      <div className="flex justify-between text-sm">
        <span>{label}</span>
        <span className="font-mono">
          {max == null ? String(used) : `${used} / ${max}`}
        </span>
      </div>
      {max != null && (
        <div
          role="meter"
          aria-label={label}
          aria-valuemin={0}
          aria-valuemax={max}
          aria-valuenow={Math.min(used, max)}
          aria-valuetext={
            over ? `${used} of ${max}, over the plan` : `${used} of ${max}`
          }
          className="h-2 bg-muted"
        >
          <div
            className={cn("h-full", over ? "bg-destructive" : "bg-primary")}
            style={{ width: `${width}%` }}
          />
        </div>
      )}
    </div>
  );
}
