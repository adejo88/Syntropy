import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  canManageBilling,
  cancelRenewalCopy,
  checkoutDialog,
  checkoutPollOutcome,
  invoiceLabel,
  isCheckoutReturn,
  paymentSettled,
  pendingCheckoutMessage,
  planAction,
  planButtonLabel,
  planTitle,
  statusSummary,
  usageWarning,
  usageNote,
  planPrice,
  showCheckout,
  type BillingView,
} from "./billing.ts";

function view(patch: Partial<BillingView> = {}): BillingView {
  return {
    billing_open: true,
    can_manage: true,
    subscription: {
      status: "active",
      billing_source: "operator",
      plan: null,
      trial_ends_at: null,
      past_due_until: null,
      current_period_end: null,
      cancel_at_period_end: false,
    },
    usage: { sites: 0, routers: 0 },
    plans: [],
    invoices: [],
    pending_checkout: null,
    ...patch,
  };
}

const growth = {
  id: "1",
  code: "growth-monthly",
  interval: "monthly",
  amount_kobo: 7500000,
  currency: "NGN",
  max_sites: 5,
  max_routers: 10,
};

describe("plan names", () => {
  it("names the catalog tiers", () => {
    assert.equal(planTitle("starter-monthly"), "Starter");
    assert.equal(planTitle("growth-monthly"), "Growth");
    assert.equal(planTitle("scale-monthly"), "Scale");
    assert.equal(planTitle("enterprise-monthly"), "Enterprise");
    assert.equal(planTitle("operator"), "Operator");
  });
});

describe("who can pay", () => {
  it("keeps checkout on the owner even when the server flag is set", () => {
    assert.equal(canManageBilling("owner", true), true);
    assert.equal(canManageBilling("admin", true), false);
    assert.equal(canManageBilling("owner", false), false);
    assert.equal(canManageBilling("cashier", true), false);
  });
});

describe("checkout return", () => {
  it("recognises the Paystack return and ignores other query state", () => {
    assert.equal(isCheckoutReturn("tab=billing&checkout=return"), true);
    assert.equal(isCheckoutReturn("tab=billing"), false);
  });
  it("waits while a checkout is still pending", () => {
    const pending = view({
      subscription: {
        ...view().subscription,
        billing_source: "paystack",
        status: "active",
        plan: growth,
      },
      pending_checkout: { plan_code: "scale-monthly", created_at: "2026-11-07T00:00:00Z" },
    });
    assert.equal(paymentSettled(pending), false);
    assert.equal(
      paymentSettled(
        view({
          subscription: {
            ...view().subscription,
            billing_source: "paystack",
            status: "active",
            plan: growth,
          },
        }),
      ),
      true,
    );
  });
});

describe("plan actions", () => {
  it("offers subscribe, switch, pay, and current", () => {
    const operator = view();
    assert.equal(planAction(operator, growth), "subscribe");
    const current = view({
      subscription: {
        ...view().subscription,
        billing_source: "paystack",
        status: "active",
        plan: growth,
      },
    });
    assert.equal(planAction(current, growth), "current");
    assert.equal(
      planAction(current, { ...growth, code: "scale-monthly", id: "2" }),
      "switch",
    );
    const due = view({
      subscription: {
        ...view().subscription,
        billing_source: "paystack",
        status: "past_due",
        plan: growth,
      },
    });
    assert.equal(planAction(due, growth), "pay");
  });
  it("describes operator billing without asking for a card", () => {
    assert.equal(statusSummary(view()).title, "Managed by Syntropy");
    assert.match(statusSummary(view()).body, /Contact Syntropy/);
  });
  it("lets a cancelled plan subscribe again without calling it a switch", () => {
    const ending = view({
      subscription: {
        ...view().subscription,
        billing_source: "paystack",
        status: "active",
        plan: growth,
        cancel_at_period_end: true,
      },
    });
    assert.equal(planAction(ending, growth), "switch");
    assert.equal(planButtonLabel(ending, growth), "Subscribe again");
    assert.equal(
      checkoutDialog({
        kind: "switch",
        name: "Growth",
        price: "₦75,000",
        samePlan: true,
      }).title,
      "Subscribe again",
    );
  });
});

describe("checkout copy", () => {
  it("stops the poll when payment is recorded and after the attempt budget", () => {
    assert.equal(checkoutPollOutcome(true, 1), "paid");
    assert.equal(checkoutPollOutcome(false, 14), "wait");
    assert.equal(checkoutPollOutcome(false, 15), "timeout");
  });
  it("states that a refresh reuses the open checkout", () => {
    assert.match(pendingCheckoutMessage("growth-monthly"), /does not start a second charge/);
    assert.equal(invoiceLabel("success"), "Paid");
    assert.match(cancelRenewalCopy(null), /until the current period ends/);
  });
  it("warns only when a Paystack plan is over its cap", () => {
    assert.equal(usageWarning(view()), null);
    const over = view({
      subscription: {
        ...view().subscription,
        billing_source: "paystack",
        status: "active",
        plan: growth,
      },
      usage: { sites: 6, routers: 1 },
    });
    assert.match(usageWarning(over) ?? "", /New sites stay blocked/);
  });
});

describe("prices and closed billing", () => {
  it("names the operator plan and never invents a price", () => {
    assert.equal(planTitle("operator"), "Operator");
    assert.equal(planPrice(null), null);
    assert.equal(planPrice(undefined), null);
    assert.equal(showCheckout(view()), false);
    const over = view({
      subscription: {
        ...view().subscription,
        plan: {
          id: "op",
          code: "operator",
          interval: "monthly",
          amount_kobo: null,
          currency: "NGN",
          max_sites: 1,
          max_routers: 2,
        },
      },
      usage: { sites: 2, routers: 1 },
    });
    assert.match(usageNote(over) ?? "", /listed limits/);
    assert.equal(usageWarning(over), null);
  });
});
