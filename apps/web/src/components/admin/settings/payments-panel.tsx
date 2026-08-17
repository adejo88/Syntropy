"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Check,
  Copy,
  CreditCard,
  ExternalLink,
  Eye,
  EyeOff,
  Loader2,
  Settings2,
} from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type PaymentProviderId,
  type PaymentProviderPublic,
} from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

const PROVIDERS: {
  id: PaymentProviderId;
  name: string;
  blurb: string;
  docs: string;
  fields: {
    key: string;
    label: string;
    placeholder: string;
    secret?: boolean;
    optional?: boolean;
  }[];
}[] = [
  {
    id: "paystack",
    name: "Paystack",
    blurb: "Cards, bank transfer, USSD — most common for Nigerian hotspots.",
    docs: "https://dashboard.paystack.com/#/settings/developer",
    fields: [
      {
        key: "public_key",
        label: "Public key",
        placeholder: "pk_test_xxxxxxxx (from Paystack → API Keys)",
      },
      {
        key: "secret",
        label: "Secret key",
        placeholder: "sk_test_xxxxxxxx (never an email)",
        secret: true,
      },
    ],
  },
  {
    id: "monnify",
    name: "Monnify",
    blurb: "Hosted checkout with transfer, card, and USSD.",
    docs: "https://app.monnify.com/developer",
    fields: [
      {
        key: "api_key",
        label: "API key",
        placeholder: "MK_TEST_… or MK_PROD_…",
      },
      {
        key: "secret_key",
        label: "Secret key",
        placeholder: "Secret key from Monnify",
        secret: true,
      },
      {
        key: "contract_code",
        label: "Contract code",
        placeholder: "Contract code",
      },
    ],
  },
  {
    id: "opay",
    name: "OPay",
    blurb: "Cashier Express — wallet-first checkout for mobile users.",
    docs: "https://documentation.opaycheckout.com/",
    fields: [
      {
        key: "merchant_id",
        label: "Merchant ID",
        placeholder: "OPay merchant id",
      },
      {
        key: "secret_key",
        label: "Secret key",
        placeholder: "Private key / secret",
        secret: true,
      },
      {
        key: "public_key",
        label: "Public key",
        placeholder: "OPAYPUB… (required for Cashier create)",
      },
    ],
  },
];

function mask(v: string | undefined): string {
  if (!v) return "—";
  if (v.length < 10) return "••••";
  return `${v.slice(0, 8)}…${v.slice(-4)}`;
}

function publicSummary(p: PaymentProviderPublic): string {
  const cfg = p.public_config || {};
  if (p.provider === "paystack" && typeof cfg.public_key === "string") {
    return mask(cfg.public_key);
  }
  if (p.provider === "monnify") {
    const parts = [
      typeof cfg.api_key === "string" ? mask(cfg.api_key) : null,
      typeof cfg.contract_code === "string" ? `contract ${cfg.contract_code}` : null,
    ].filter(Boolean);
    return parts.join(" · ") || "—";
  }
  if (p.provider === "opay" && typeof cfg.merchant_id === "string") {
    return `merchant ${cfg.merchant_id}`;
  }
  return p.configured ? "Credentials stored" : "Not connected";
}

export function PaymentsPanel({ token }: { token: string }) {
  const [items, setItems] = useState<PaymentProviderPublic[]>([]);
  const [loading, setLoading] = useState(true);
  const [sheetProvider, setSheetProvider] = useState<PaymentProviderId | null>(
    null,
  );
  const [form, setForm] = useState<Record<string, string>>({});
  const [showSecret, setShowSecret] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [toggling, setToggling] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await authFetch("/v1/orgs/me/payment-providers", token);
      if (res.ok) {
        const body = await res.json();
        setItems(body.items ?? []);
      } else if (res.status === 404) {
        const pRes = await authFetch("/v1/orgs/me/paystack", token);
        if (pRes.ok) {
          const p = await pRes.json();
          setItems([
            {
              provider: "paystack",
              enabled: true,
              environment: p.public_key?.startsWith("pk_live_")
                ? "live"
                : "test",
              public_config: { public_key: p.public_key },
              webhook_url: p.webhook_url,
              configured: Boolean(p.public_key),
              updated_at: p.updated_at,
            },
            {
              provider: "monnify",
              enabled: false,
              environment: "test",
              public_config: {},
              configured: false,
            },
            {
              provider: "opay",
              enabled: false,
              environment: "test",
              public_config: {},
              configured: false,
            },
          ]);
        }
      }
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(t);
  }, [load]);

  const byId = Object.fromEntries(items.map((i) => [i.provider, i])) as Record<
    string,
    PaymentProviderPublic | undefined
  >;

  const openSheet = (id: PaymentProviderId) => {
    setSheetProvider(id);
    const existing = byId[id];
    setForm({
      environment: existing?.environment === "live" ? "live" : "test",
    });
    setShowSecret({});
    setError(null);
  };

  const save = async () => {
    if (!sheetProvider) return;
    const meta = PROVIDERS.find((p) => p.id === sheetProvider)!;
    const body: Record<string, string | boolean> = {
      enabled: true,
      environment: form.environment === "live" ? "live" : "test",
    };

    for (const f of meta.fields) {
      const v = (form[f.key] || "").trim();
      if (!v && !f.optional) {
        setError(`${f.label} is required`);
        return;
      }
      if (v) body[f.key] = v;
    }

    if (sheetProvider === "paystack") {
      const pk = String(body.public_key || "");
      const sk = String(body.secret || "");
      if (!/^pk_(test|live)_/.test(pk)) {
        setError("Public key must start with pk_test_ or pk_live_ — not an email.");
        return;
      }
      if (!/^sk_(test|live)_/.test(sk)) {
        setError("Secret key must start with sk_test_ or sk_live_.");
        return;
      }
    }

    if (sheetProvider === "paystack" && typeof body.public_key === "string") {
      body.environment = body.public_key.startsWith("pk_live_")
        ? "live"
        : "test";
    }
    if (sheetProvider === "monnify" && typeof body.api_key === "string") {
      body.environment = body.api_key.startsWith("MK_PROD_") ? "live" : "test";
    }
    if (sheetProvider === "opay" && typeof body.public_key === "string") {
      body.environment = /live|OPAYPUB.*[Ll]ive/.test(body.public_key)
        ? "live"
        : "test";
    }

    setError(null);
    setSaving(true);
    try {
      const res = await authFetch(
        `/v1/orgs/me/payment-providers/${sheetProvider}`,
        token,
        { method: "PUT", body: JSON.stringify(body) },
      );
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        setError(err.error?.message || "Failed to save credentials");
        return;
      }
      toast.success(`${meta.name} connected`);
      setSheetProvider(null);
      setForm({});
      await load();
    } catch {
      setError("Network error");
    } finally {
      setSaving(false);
    }
  };

  const toggle = async (provider: PaymentProviderId, enabled: boolean) => {
    setToggling(provider);
    try {
      const res = await authFetch(
        `/v1/orgs/me/payment-providers/${provider}`,
        token,
        { method: "PATCH", body: JSON.stringify({ enabled }) },
      );
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        toast.error(err.error?.message || "Could not update status");
        return;
      }
      toast.success(
        enabled ? "Shown at Gate checkout" : "Hidden from Gate checkout",
      );
      await load();
    } finally {
      setToggling(null);
    }
  };

  const copyWebhook = async (provider: string, url?: string) => {
    if (!url) return;
    await navigator.clipboard.writeText(url);
    setCopied(provider);
    toast.success("Webhook URL copied");
    setTimeout(() => setCopied(null), 2000);
  };

  if (loading) {
    return (
      <div className="space-y-3">
        <Skeleton className="h-20 w-full" />
        <Skeleton className="h-20 w-full" />
        <Skeleton className="h-20 w-full" />
      </div>
    );
  }

  const anyReady = items.some((i) => i.enabled && i.configured);
  const activeMeta = PROVIDERS.find((p) => p.id === sheetProvider);
  const activeStatus = sheetProvider ? byId[sheetProvider] : undefined;

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-border bg-gradient-to-br from-primary/5 via-background to-background p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <div className="rounded-lg bg-primary/15 p-2 text-primary">
              <CreditCard className="size-5" />
            </div>
            <div>
              <h3 className="text-lg font-semibold tracking-tight">
                Payment plugins
              </h3>
              <p className="mt-1 max-w-lg text-sm text-muted-foreground">
                Strategy-style adapters: connect Paystack, Monnify, or OPay with
                your own keys. Any enabled plugin appears at Gate checkout —
                none is hard-coded as the only option.
              </p>
            </div>
          </div>
          <Badge
            variant={anyReady ? "default" : "outline"}
            className="text-[10px] uppercase"
          >
            {anyReady ? "Checkout ready" : "Setup needed"}
          </Badge>
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-1">
        {PROVIDERS.map((meta) => {
          const status = byId[meta.id];
          const connected = Boolean(status?.configured);
          const live = status?.enabled && connected;

          return (
            <div
              key={meta.id}
              className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 shadow-sm sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="flex min-w-0 items-start gap-3">
                <div
                  className={cn(
                    "mt-0.5 flex size-9 shrink-0 items-center justify-center border",
                    live
                      ? "border-primary/40 bg-primary/10 text-primary"
                      : "border-border bg-muted/40 text-muted-foreground",
                  )}
                >
                  <CreditCard className="size-4" />
                </div>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="text-sm font-semibold">{meta.name}</p>
                    {connected ? (
                      <Badge
                        variant={status?.enabled ? "default" : "secondary"}
                        className="text-[10px] uppercase"
                      >
                        {status?.enabled
                          ? status.environment || "on"
                          : "disabled"}
                      </Badge>
                    ) : (
                      <Badge variant="outline" className="text-[10px]">
                        Not connected
                      </Badge>
                    )}
                  </div>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {meta.blurb}
                  </p>
                  {connected && (
                    <p className="mt-1 font-mono text-[11px] text-muted-foreground">
                      {publicSummary(status!)}
                    </p>
                  )}
                  {meta.id === "paystack" &&
                    connected &&
                    typeof status?.public_config?.public_key === "string" &&
                    !status.public_config.public_key.startsWith("pk_") && (
                      <p className="mt-1 text-[11px] text-destructive">
                        Saved public key is not a Paystack key. Open Manage and
                        paste pk_test_… / sk_test_…
                      </p>
                    )}
                </div>
              </div>

              <div className="flex shrink-0 flex-wrap items-center gap-2 sm:justify-end">
                {connected && status?.webhook_url && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() =>
                      void copyWebhook(meta.id, status.webhook_url)
                    }
                  >
                    {copied === meta.id ? (
                      <Check className="size-4 text-emerald-500" />
                    ) : (
                      <Copy className="size-4" />
                    )}
                    Webhook
                  </Button>
                )}
                {connected && (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={toggling === meta.id}
                    onClick={() => void toggle(meta.id, !status!.enabled)}
                  >
                    {toggling === meta.id ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : null}
                    {status?.enabled ? "Disable" : "Enable"}
                  </Button>
                )}
                <Button
                  type="button"
                  size="sm"
                  variant={connected ? "outline" : "default"}
                  onClick={() => openSheet(meta.id)}
                >
                  <Settings2 className="size-4" />
                  {connected ? "Manage" : "Connect"}
                </Button>
              </div>
            </div>
          );
        })}
      </div>

      <p className="text-xs text-muted-foreground">
        After connecting, paste the webhook URL into each provider dashboard so
        paid events fulfill access automatically. Use any plugin — the portal
        picks enabled gateways at checkout.
      </p>

      <Sheet
        open={sheetProvider !== null}
        onOpenChange={(open) => {
          if (!open) {
            setSheetProvider(null);
            setForm({});
            setError(null);
          }
        }}
      >
        <SheetContent
          side="right"
          className="w-full sm:max-w-md overflow-y-auto"
        >
          {activeMeta && (
            <>
              <SheetHeader>
                <SheetTitle className="normal-case tracking-tight">
                  {activeStatus?.configured ? "Update" : "Connect"}{" "}
                  {activeMeta.name}
                </SheetTitle>
                <SheetDescription>
                  Keys are encrypted at rest and never shown again after save.
                  {activeStatus?.configured
                    ? " Enter new keys only if you are rotating credentials."
                    : ""}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-col gap-5 px-8 pb-4">
                {activeStatus?.webhook_url && (
                  <div className="space-y-2">
                    <Label className="text-xs uppercase tracking-wider text-muted-foreground">
                      Webhook URL
                    </Label>
                    <code className="block break-all border border-border bg-muted/30 p-3 font-mono text-[11px]">
                      {activeStatus.webhook_url}
                    </code>
                    <p className="text-[11px] text-muted-foreground">
                      {activeMeta.id === "paystack"
                        ? "Paste in Paystack Dashboard → Settings → API Keys & Webhooks."
                        : activeMeta.id === "monnify"
                          ? "Paste in Monnify → Settings → Developer → Webhook URL."
                          : "Paste in OPay → API Keys & Webhooks (callback URL)."}
                    </p>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() =>
                        void copyWebhook(
                          activeMeta.id,
                          activeStatus.webhook_url,
                        )
                      }
                    >
                      {copied === activeMeta.id ? (
                        <Check className="size-4 text-emerald-500" />
                      ) : (
                        <Copy className="size-4" />
                      )}
                      Copy webhook URL
                    </Button>
                  </div>
                )}

                {error && (
                  <Alert variant="destructive">
                    <AlertDescription className="text-xs">{error}</AlertDescription>
                  </Alert>
                )}

                <div className="space-y-1.5">
                  <Label>Environment</Label>
                  <div className="grid grid-cols-2 gap-2">
                    {(["test", "live"] as const).map((env) => (
                      <button
                        key={env}
                        type="button"
                        className={cn(
                          "h-11 rounded-md border text-sm font-semibold capitalize",
                          (form.environment || "test") === env
                            ? "border-primary bg-primary text-primary-foreground"
                            : "border-border bg-background",
                        )}
                        onClick={() =>
                          setForm((prev) => ({ ...prev, environment: env }))
                        }
                      >
                        {env}
                      </button>
                    ))}
                  </div>
                  <p className="text-[11px] text-muted-foreground">
                    Must match the keys you paste (sandbox vs production).
                  </p>
                </div>

                {activeMeta.fields.map((f) => (
                  <div key={f.key} className="space-y-1.5">
                    <Label htmlFor={`pay-${f.key}`}>
                      {f.label}
                      {f.optional ? (
                        <span className="ml-1 font-normal text-muted-foreground">
                          (optional)
                        </span>
                      ) : null}
                    </Label>
                    <div className="relative">
                      <Input
                        id={`pay-${f.key}`}
                        type={
                          f.secret && !showSecret[f.key] ? "password" : "text"
                        }
                        autoComplete="off"
                        spellCheck={false}
                        placeholder={f.placeholder}
                        value={form[f.key] || ""}
                        onChange={(e) =>
                          setForm((prev) => ({
                            ...prev,
                            [f.key]: e.target.value,
                          }))
                        }
                        className="font-mono text-sm pr-10"
                      />
                      {f.secret && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          className="absolute right-0 top-1/2 -translate-y-1/2"
                          onClick={() =>
                            setShowSecret((s) => ({
                              ...s,
                              [f.key]: !s[f.key],
                            }))
                          }
                          aria-label="Toggle secret visibility"
                        >
                          {showSecret[f.key] ? (
                            <EyeOff className="size-4" />
                          ) : (
                            <Eye className="size-4" />
                          )}
                        </Button>
                      )}
                    </div>
                  </div>
                ))}

                <a
                  href={activeMeta.docs}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 text-xs text-primary hover:underline"
                >
                  Open {activeMeta.name} docs
                  <ExternalLink className="size-3" />
                </a>
              </div>

              <SheetFooter>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setSheetProvider(null)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  disabled={saving}
                  onClick={() => void save()}
                >
                  {saving && <Loader2 className="size-4 animate-spin" />}
                  {activeStatus?.configured
                    ? "Rotate keys"
                    : `Connect ${activeMeta.name}`}
                </Button>
              </SheetFooter>
            </>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
