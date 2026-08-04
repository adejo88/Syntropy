"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { apiBase, formatNaira, getIntent } from "@/lib/api";
import { CredentialsCard } from "@/components/portal/credentials-card";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";

type Intent = {
  id: string;
  status: string;
  amount_kobo: number;
  paystack_reference: string;
  authorization_url?: string;
  entitlement_id?: string;
  service_type?: string;
  package_snapshot?: { service_type?: string };
};

export default function IntentStatusPage() {
  const params = useParams<{ slug: string; intentId: string }>();
  const [intent, setIntent] = useState<Intent | null>(null);
  const [login, setLogin] = useState<{
    username: string;
    password: string;
    kind: "hotspot" | "pppoe";
    framed_pool?: string | null;
  } | null>(null);
  const [restore, setRestore] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      try {
        const data = await getIntent(params.intentId);
        if (cancelled) return;
        setIntent(data);
        if (
          (data.status === "fulfilled" ||
            data.status === "fulfillment_pending") &&
          data.entitlement_id
        ) {
          const svc =
            data.service_type ||
            data.package_snapshot?.service_type ||
            "hotspot";
          if (svc === "pppoe") {
            const res = await fetch(
              `${apiBase()}/v1/portal/pppoe/credentials/${data.entitlement_id}`,
            );
            if (res.ok) {
              const body = await res.json();
              if (body.password) {
                setLogin({
                  username: body.username,
                  password: body.password,
                  kind: "pppoe",
                  framed_pool: body.framed_pool,
                });
              }
            }
          } else {
            const res = await fetch(
              `${apiBase()}/v1/portal/entitlements/${data.entitlement_id}/hotspot_login`,
            );
            if (res.ok) {
              const body = await res.json();
              if (body.hotspot_login?.password) {
                setLogin({
                  username: body.hotspot_login.username,
                  password: body.hotspot_login.password,
                  kind: "hotspot",
                });
              }
              if (body.restore_token) setRestore(body.restore_token);
            }
          }
        }
      } catch (e) {
        if (!cancelled)
          setError(e instanceof Error ? e.message : "Could not load status");
      }
    };
    tick();
    const id = setInterval(tick, 2000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [params.intentId]);

  const done =
    intent?.status === "fulfilled" || intent?.status === "fulfillment_pending";

  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-lg flex-col bg-background px-4 py-8 text-foreground">
      <p className="font-mono text-[10px] font-semibold tracking-widest text-primary uppercase">
        Gate
      </p>
      <h1 className="mt-2 text-2xl font-semibold tracking-tight">
        Payment status
      </h1>
      <p className="mt-1 text-sm text-muted-foreground">
        Stay on this page until access is ready.
      </p>

      {error && (
        <Alert variant="destructive" className="mt-6">
          <AlertTitle>Error</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Card className="mt-6" size="sm">
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <CardTitle className="normal-case tracking-tight text-base">
              Intent
            </CardTitle>
            {intent ? (
              <Badge
                variant={done ? "default" : "secondary"}
                className={done ? "text-success" : undefined}
              >
                {intent.status}
              </Badge>
            ) : (
              <Loader2 className="size-4 animate-spin text-muted-foreground" />
            )}
          </div>
          <CardDescription>
            We poll Core every few seconds after Paystack confirms payment.
          </CardDescription>
        </CardHeader>
        {intent && (
          <CardContent className="space-y-3 text-sm">
            <Row label="Amount" value={formatNaira(intent.amount_kobo)} />
            <Row label="Reference" value={intent.paystack_reference} mono />
            {intent.authorization_url && (
              <a
                href={intent.authorization_url}
                className="inline-flex min-h-11 items-center text-primary underline-offset-4 hover:underline"
              >
                Open Paystack checkout
              </a>
            )}
          </CardContent>
        )}
      </Card>

      {login && (
        <div className="mt-4">
          <CredentialsCard
            title={
              login.kind === "pppoe" ? "PPPoE credentials" : "Hotspot login"
            }
            description={
              login.kind === "pppoe"
                ? "Password is shown once. Configure on the CPE or client dialer."
                : "Password is shown once. Use these on the MikroTik login page."
            }
            username={login.username}
            password={login.password}
            restoreToken={restore}
            framedPool={login.framed_pool}
          />
        </div>
      )}
    </div>
  );
}

function Row({
  label,
  value,
  mono,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="flex justify-between gap-3">
      <span className="text-muted-foreground">{label}</span>
      <span className={mono ? "break-all text-right font-mono text-xs" : ""}>
        {value}
      </span>
    </div>
  );
}
