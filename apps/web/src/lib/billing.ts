export type BillingPlan = {
  id: string;
  code: string;
  interval: string;
  amount_kobo: number | null;
  currency: string;
  max_sites: number;
  max_routers: number;
};

export type BillingInvoice = {
  id: string;
  amount_kobo: number;
  status: string;
  paid_at: string | null;
  created_at: string;
};

export type BillingView = {
  billing_open: boolean;
  can_manage: boolean;
  subscription: {
    status: string;
    billing_source: string;
    plan: BillingPlan | null;
    trial_ends_at: string | null;
    past_due_until: string | null;
    current_period_end: string | null;
    cancel_at_period_end: boolean;
  };
  usage: { sites: number; routers: number };
  plans: BillingPlan[];
  invoices: BillingInvoice[];
  pending_checkout: { plan_code: string; created_at: string } | null;
};

export function planTitle(code: string): string {
  switch (code) {
    case "starter-monthly":
      return "Starter";
    case "growth-monthly":
      return "Growth";
    case "scale-monthly":
      return "Scale";
    case "enterprise-monthly":
      return "Enterprise";
    case "operator":
      return "Operator";
    default: {
      const name = code.replace(/-monthly$/, "").replace(/-/g, " ");
      if (!name) return "Plan";
      return name.charAt(0).toUpperCase() + name.slice(1);
    }
  }
}

/** The API allows checkout only for the organization owner. */
export function canManageBilling(
  role: string | undefined,
  serverAllows: boolean,
): boolean {
  return serverAllows && role === "owner";
}

export function isCheckoutReturn(query: string): boolean {
  return new URLSearchParams(query).get("checkout") === "return";
}

/** Paystack has recorded the subscription. A pending checkout is still unpaid. */
export function paymentSettled(view: BillingView): boolean {
  const status = view.subscription.status;
  return (
    view.subscription.billing_source === "paystack" &&
    (status === "active" || status === "trialing") &&
    view.pending_checkout == null
  );
}

export function planAction(
  view: BillingView,
  plan: BillingPlan,
): "current" | "pay" | "switch" | "subscribe" {
  const current = view.subscription.plan?.code === plan.code;
  const paid = view.subscription.billing_source === "paystack";
  if (current && paid && view.subscription.status === "past_due") return "pay";
  if (
    current &&
    paid &&
    (view.subscription.status === "active" ||
      view.subscription.status === "trialing") &&
    !view.subscription.cancel_at_period_end
  ) {
    return "current";
  }
  if (paid && view.subscription.plan) return "switch";
  return "subscribe";
}

export const paymentConfirmedCopy =
  "Paystack confirmed the payment. This plan is active.";

export const paymentPendingCopy =
  "Paystack has not confirmed the payment yet. Stay on this page and refresh to check again. A bank debit without a confirmed plan is not an active subscription.";

export const checkoutPollLimit = 15;

/** Stop when Paystack has recorded the plan, or after the poll budget. */
export function checkoutPollOutcome(
  settled: boolean,
  attempts: number,
): "wait" | "paid" | "timeout" {
  if (settled) return "paid";
  if (attempts >= checkoutPollLimit) return "timeout";
  return "wait";
}

export function planButtonLabel(view: BillingView, plan: BillingPlan): string {
  const kind = planAction(view, plan);
  const name = planTitle(plan.code);
  if (kind === "current") return "Current plan";
  if (kind === "pay") return "Pay now";
  if (kind === "switch" && view.subscription.plan?.code === plan.code) {
    return "Subscribe again";
  }
  if (kind === "switch") return `Switch to ${name}`;
  return `Subscribe to ${name}`;
}

export function checkoutDialog(input: {
  kind: "pay" | "switch" | "subscribe";
  name: string;
  price: string;
  samePlan: boolean;
}): { title: string; body: string; dismiss: string } {
  if (input.kind === "pay") {
    return {
      title: "Pay now",
      body: `You pay ${input.price} today on Paystack. The plan stays past due until Paystack confirms the payment.`,
      dismiss: "Not now",
    };
  }
  if (input.kind === "switch") {
    return {
      title: input.samePlan ? "Subscribe again" : `Switch to ${input.name}`,
      body: `You pay ${input.price} today. Paystack stops the previous subscription so this company is not billed twice. Unused days on the current plan are not credited.`,
      dismiss: input.samePlan ? "Not now" : "Keep this plan",
    };
  }
  return {
    title: `Subscribe to ${input.name}`,
    body: `You pay ${input.price} today on Paystack. Syntropy records the plan when Paystack confirms the payment. The network stays as it is until then.`,
    dismiss: "Not now",
  };
}

export function pendingCheckoutMessage(planCode: string): string {
  return `A checkout for ${planTitle(planCode)} is still open. Choosing that plan again continues the same Paystack page. Refreshing this page does not start a second charge.`;
}

export function cancelRenewalCopy(periodLabel: string | null): string {
  if (!periodLabel) {
    return "You keep this plan until the current period ends. Paystack will not charge the next renewal.";
  }
  return `You keep this plan until ${periodLabel}. Paystack will not charge the next renewal.`;
}

export function invoiceLabel(status: string): string {
  switch (status) {
    case "success":
      return "Paid";
    case "failed":
      return "Failed";
    case "pending":
      return "Pending";
    case "refunded":
      return "Refunded";
    default: {
      if (!status) return "Unknown";
      return status.charAt(0).toUpperCase() + status.slice(1);
    }
  }
}

/** Caps apply only after a Paystack subscription is active. */
export function usageWarning(view: BillingView): string | null {
  const plan = view.subscription.plan;
  if (view.subscription.billing_source !== "paystack" || !plan) return null;
  const sites = view.usage.sites > plan.max_sites;
  const routers = view.usage.routers > plan.max_routers;
  if (sites && routers) {
    return "Sites and routers are over this plan. New ones stay blocked until usage is inside the cap or you switch plans.";
  }
  if (sites) {
    return "Sites are over this plan. New sites stay blocked until usage is inside the cap or you switch plans.";
  }
  if (routers) {
    return "Routers are over this plan. New routers stay blocked until usage is inside the cap or you switch plans.";
  }
  return null;
}

export function statusSummary(view: BillingView): { title: string; body: string } {
  const sub = view.subscription;
  if (sub.billing_source !== "paystack") {
    return {
      title: "Managed by Syntropy",
      body: "This company is on a Syntropy-managed plan. Card checkout is not open. Contact Syntropy if you want to change plan. Your current access is unchanged.",
    };
  }
  if (sub.cancel_at_period_end && sub.status !== "suspended") {
    return {
      title: "Renewal cancelled",
      body: "Paystack will not charge the next renewal. Access continues until the current period ends.",
    };
  }
  switch (sub.status) {
    case "active":
      return {
        title: "Active",
        body: "The subscription is current. Sites and routers stay inside this plan.",
      };
    case "trialing":
      return {
        title: "Trial",
        body: "The trial is running. Sites and routers stay inside this plan.",
      };
    case "past_due":
      return {
        title: "Past due",
        body: "The renewal was not paid. Selling can continue. New sites and routers wait until the invoice is paid.",
      };
    case "suspended":
      return {
        title: "Suspended",
        body: "The subscription is suspended. The owner can open this page and subscribe again. Selling and new routers stay off until then.",
      };
    case "pending":
      return {
        title: "Waiting for payment",
        body: "Checkout has not been confirmed. Paystack is the record of payment.",
      };
    default:
      return { title: sub.status || "Subscription", body: "Subscription record loaded." };
  }
}

/** A price is only shown when the plan actually has one. Never invent a figure. */
export function planPrice(amountKobo: number | null | undefined, currency = "NGN"): string | null {
  if (amountKobo == null || !Number.isFinite(amountKobo)) return null;
  if (currency !== "NGN") {
    return `${(amountKobo / 100).toLocaleString()} ${currency} / month`;
  }
  const naira = (amountKobo / 100).toLocaleString("en-NG", {
    style: "currency",
    currency: "NGN",
    maximumFractionDigits: 0,
  });
  return `${naira} / month`;
}

/** Informational note when usage is over listed limits and caps are not billed. */
export function usageNote(view: BillingView): string | null {
  const paid = usageWarning(view);
  if (paid) return paid;
  const plan = view.subscription.plan;
  if (!plan) return null;
  const over =
    view.usage.sites > plan.max_sites || view.usage.routers > plan.max_routers;
  if (!over) return null;
  return "Usage is above this plan's listed limits. Those limits are a guide until plan caps are enforced.";
}

/** True when the page should offer card checkout. Local and current production stay off. */
export function showCheckout(view: BillingView): boolean {
  return (
    view.billing_open &&
    view.plans.some((plan) => plan.amount_kobo != null && plan.amount_kobo > 0)
  );
}
