"use client";

import { use, useEffect, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  CreditCard,
  Info,
  ShieldAlert,
} from "lucide-react";
import { AdminShell } from "@/components/admin/admin-shell";
import { PlatformGuard } from "@/components/admin/platform-guard";
import { useAdminSession } from "@/components/admin/use-admin-session";
import {
  authFailed,
  formatKobo,
  formatWhen,
  getOrg,
  getSubscription,
  message,
  type OrgRow,
  type OrgSubscription,
} from "@/lib/platform-api";
import { formatNaira } from "@/lib/api";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";

export default function PlatformOrgSubscriptionPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const { token, logout } = useAdminSession();

  return (
    <PlatformGuard>
      <AdminShell
        title="Tenant Subscription"
        subtitle="Platform plan tier, billing state, and feature capabilities"
        onLogout={logout}
      >
        <OrgSubscriptionContent
          id={id}
          token={token ?? ""}
          onForbidden={() => logout("Session expired or unauthorized")}
        />
      </AdminShell>
    </PlatformGuard>
  );
}

function OrgSubscriptionContent({
  id,
  token,
  onForbidden,
}: {
  id: string;
  token: string;
  onForbidden: () => void;
}) {
  const [org, setOrg] = useState<OrgRow | null>(null);
  const [sub, setSub] = useState<OrgSubscription | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancel = false;
    if (!token) return;

    Promise.all([getOrg(id, token), getSubscription(id, token)])
      .then(([orgData, subData]) => {
        if (!cancel) {
          setOrg(orgData);
          setSub(subData);
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        setLoading(false);
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load subscription details."));
      });

    return () => {
      cancel = true;
    };
  }, [id, token, onForbidden]);

  const statusDetails = (status: string) => {
    switch (status.toLowerCase()) {
      case "active":
        return {
          title: "Operating Normally",
          desc: "Subscription is current. The company can enroll routers, run sites, and sell vouchers inside their plan quotas.",
          badgeClass: "border-emerald-500/40 text-emerald-600",
        };
      case "trialing":
        return {
          title: "Trial Period Active",
          desc: "Trial clock is running (default 14 days). Can sign in, enroll routers, and sell within plan limits.",
          badgeClass: "border-primary/40 text-primary",
        };
      case "past_due":
        return {
          title: "Past Due (Grace Period)",
          desc: "Payment renewal failed. In grace period (default 7 days). Can sign in and sell, but cannot add new sites or routers.",
          badgeClass: "border-amber-500/40 text-amber-600",
        };
      case "suspended":
        return {
          title: "Suspended For Non-Payment",
          desc: "Grace period expired or payment processor subscription cancelled. Tenant owner can only open billing to renew.",
          badgeClass: "border-destructive/40 text-destructive",
        };
      case "pending":
        return {
          title: "Pending Activation",
          desc: "Account created but subscription checkout has not completed.",
          badgeClass: "border-muted-foreground/40 text-muted-foreground",
        };
      default:
        return {
          title: status,
          desc: "Subscription record present.",
          badgeClass: "",
        };
    }
  };

  const details = statusDetails(sub?.status ?? "unknown");

  return (
    <div className="space-y-6">
      <div>
        <Link
          href={`/admin/platform/organizations/${id}`}
          className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase text-muted-foreground hover:text-foreground transition-colors mb-2"
        >
          <ArrowLeft className="size-3" />
          <span>Back to {org?.name ?? "Organization"}</span>
        </Link>
      </div>

      <div className="flex flex-col gap-2 border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight uppercase">
          {loading ? (
            <Skeleton className="h-8 w-64 inline-block" />
          ) : (
            `${org?.name ?? "Organization"} Subscription`
          )}
        </h1>
        <p className="text-xs text-muted-foreground font-mono">
          Organization ID: {id}
        </p>
      </div>

      {error ? (
        <Alert variant="destructive">
          <ShieldAlert className="size-4" />
          <AlertTitle>Subscription Notice</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold">
              Subscription Status
            </CardTitle>
            <CardDescription>
              Platform fee state and renewal timeline
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Status
              </span>
              <Badge
                variant="outline"
                className={`font-mono text-xs uppercase ${details.badgeClass}`}
              >
                {sub?.status ?? "—"}
              </Badge>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Billing Source
              </span>
              <span className="font-mono text-xs uppercase">
                {sub?.billing_source ?? "manual"}
              </span>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Plan Amount
              </span>
              <span className="font-mono text-xs">
                {sub?.amount_kobo != null
                  ? `${formatNaira(sub.amount_kobo)} (${formatKobo(sub.amount_kobo)})`
                  : "—"}
              </span>
            </div>

            <div className="flex items-center justify-between border-b border-border pb-3">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Trial Ends At
              </span>
              <span className="font-mono text-xs">
                {formatWhen(sub?.trial_ends_at)}
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span className="text-xs uppercase tracking-wider text-muted-foreground">
                Past Due Until
              </span>
              <span className="font-mono text-xs">
                {formatWhen(sub?.past_due_until)}
              </span>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base uppercase tracking-wider font-semibold flex items-center gap-2">
              <CreditCard className="size-4 text-primary" />
              <span>{details.title}</span>
            </CardTitle>
            <CardDescription>
              Operational impact on tenant network
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4 text-xs leading-relaxed text-muted-foreground">
            <p>{details.desc}</p>
            <div className="border border-border bg-muted/40 p-3.5 space-y-2 font-mono text-[11px]">
              <div className="flex justify-between">
                <span>Hotspot Vouchers:</span>
                <span className="text-foreground font-semibold">
                  {sub?.status === "suspended" ? "Blocked" : "Enabled"}
                </span>
              </div>
              <div className="flex justify-between">
                <span>Hardware Enrollment:</span>
                <span className="text-foreground font-semibold">
                  {sub?.status === "active" || sub?.status === "trialing"
                    ? "Quota Governed"
                    : "Locked"}
                </span>
              </div>
              <div className="flex justify-between">
                <span>Admin Console:</span>
                <span className="text-foreground font-semibold">
                  {sub?.status === "suspended" ? "Billing Only" : "Full Access"}
                </span>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>

      <Alert>
        <Info className="size-4 text-primary" />
        <AlertTitle className="text-xs uppercase tracking-wider">
          Platform Subscription Policy
        </AlertTitle>
        <AlertDescription className="text-xs leading-relaxed">
          Platform subscriptions are billed via Syntropy&apos;s Paystack merchant
          account directly to the organization owner. They do not mix with guest
          voucher revenues or the tenant&apos;s customer journals.
        </AlertDescription>
      </Alert>
    </div>
  );
}
