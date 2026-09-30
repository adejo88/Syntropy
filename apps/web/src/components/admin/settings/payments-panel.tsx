"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  ArrowUpRight,
  Check,
  CheckCircle2,
  Copy,
  CreditCard,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  KeyRound,
  Loader2,
  Lock,
  RefreshCw,
  Settings2,
  ShieldCheck,
  Smartphone,
  Zap,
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
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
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

interface ProviderMetadata {
  id: PaymentProviderId;
  name: string;
  tagline: string;
  description: string;
  rails: string[];
  docs: string;
  popular?: boolean;
  fields: {
    key: string;
    label: string;
    placeholder: string;
    secret?: boolean;
    optional?: boolean;
    helper?: string;
  }[];
}

const PROVIDERS: ProviderMetadata[] = [
  {
    id: "paystack",
    name: "Paystack",
    tagline: "Debit Cards, Instant Bank Transfer, USSD & Apple Pay",
    description: "Standard checkout engine for Nigerian and West African hotspot networks.",
    rails: ["Cards (Visa/Mastercard/Verve)", "NIBSS Bank Transfer", "USSD", "Apple Pay"],
    docs: "https://dashboard.paystack.com/#/settings/developer",
    popular: true,
    fields: [
      {
        key: "public_key",
        label: "Public Key",
        placeholder: "pk_test_xxxxxxxx or pk_live_xxxxxxxx",
        helper: "Found under Paystack Dashboard → Settings → API Keys & Webhooks.",
      },
      {
        key: "secret",
        label: "Secret Key",
        placeholder: "sk_test_xxxxxxxx or sk_live_xxxxxxxx",
        secret: true,
        helper: "Stored with KMS encryption at rest. Never displayed again after save.",
      },
    ],
  },
  {
    id: "monnify",
    name: "Monnify",
    tagline: "Dynamic Virtual Accounts, Cards & USSD",
    description: "Moniepoint's payment gateway with high-conversion dynamic account transfers.",
    rails: ["Reserved Bank Accounts", "Direct Debit", "Card", "USSD"],
    docs: "https://app.monnify.com/developer",
    fields: [
      {
        key: "api_key",
        label: "API Key",
        placeholder: "MK_TEST_… or MK_PROD_…",
        helper: "Generated in Monnify Dashboard → Developer settings.",
      },
      {
        key: "secret_key",
        label: "Secret Key",
        placeholder: "Secret key from Monnify",
        secret: true,
      },
      {
        key: "contract_code",
        label: "Contract Code",
        placeholder: "e.g. 1234567890",
        helper: "Your Monnify merchant contract code.",
      },
    ],
  },
  {
    id: "opay",
    name: "OPay",
    tagline: "OPay Wallet, Cashier Express & QR Pay",
    description: "Fast mobile checkout preferred by millions of digital wallet users in Nigeria.",
    rails: ["OPay Wallet Balance", "Debit Cards", "Bank Transfer"],
    docs: "https://documentation.opaycheckout.com/",
    fields: [
      {
        key: "merchant_id",
        label: "Merchant ID",
        placeholder: "OPay merchant account ID",
      },
      {
        key: "secret_key",
        label: "Private / Secret Key",
        placeholder: "Merchant secret key",
        secret: true,
      },
      {
        key: "public_key",
        label: "Public Key",
        placeholder: "OPAYPUB… (Required for Cashier checkout)",
      },
    ],
  },
];

function maskKey(v: string | undefined): string {
  if (!v) return "—";
  if (v.length < 12) return "••••••••";
  return `${v.slice(0, 8)}…${v.slice(-4)}`;
}

function getProviderSummary(p: PaymentProviderPublic): string {
  const cfg = p.public_config || {};
  if (p.provider === "paystack" && typeof cfg.public_key === "string") {
    return maskKey(cfg.public_key);
  }
  if (p.provider === "monnify") {
    const parts = [
      typeof cfg.api_key === "string" ? maskKey(cfg.api_key) : null,
      typeof cfg.contract_code === "string" ? `Contract: ${cfg.contract_code}` : null,
    ].filter(Boolean);
    return parts.join(" · ") || "Configured";
  }
  if (p.provider === "opay" && typeof cfg.merchant_id === "string") {
    return `Merchant ID: ${cfg.merchant_id}`;
  }
  return p.configured ? "Credentials Stored" : "Not Connected";
}

export function PaymentsPanel({ token }: { token: string }) {
  const [items, setItems] = useState<PaymentProviderPublic[]>([]);
  const [loading, setLoading] = useState(true);
  const [sheetProvider, setSheetProvider] = useState<PaymentProviderId | null>(null);
  const [form, setForm] = useState<Record<string, string>>({});
  const [showSecret, setShowSecret] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [toggling, setToggling] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [copiedWebhook, setCopiedWebhook] = useState<string | null>(null);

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
              environment: p.public_key?.startsWith("pk_live_") ? "live" : "test",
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
        setError("Public key must start with pk_test_ or pk_live_ — not an email address.");
        return;
      }
      if (!/^sk_(test|live)_/.test(sk)) {
        setError("Secret key must start with sk_test_ or sk_live_.");
        return;
      }
      body.environment = pk.startsWith("pk_live_") ? "live" : "test";
    }

    if (sheetProvider === "monnify" && typeof body.api_key === "string") {
      body.environment = body.api_key.startsWith("MK_PROD_") ? "live" : "test";
    }

    if (sheetProvider === "opay" && typeof body.public_key === "string") {
      body.environment = /live|OPAYPUB.*[Ll]ive/.test(body.public_key) ? "live" : "test";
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
        setError(err.error?.message || "Failed to save gateway credentials");
        return;
      }
      toast.success(`${meta.name} connected successfully`);
      setSheetProvider(null);
      setForm({});
      await load();
    } catch {
      setError("Network error while connecting gateway");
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
        toast.error(err.error?.message || "Could not update gateway state");
        return;
      }
      toast.success(
        enabled
          ? `${provider.toUpperCase()} is now visible at captive portal checkout`
          : `${provider.toUpperCase()} disabled from portal checkout`,
      );
      await load();
    } finally {
      setToggling(null);
    }
  };

  const copyWebhook = async (provider: string, url?: string) => {
    if (!url) return;
    await navigator.clipboard.writeText(url);
    setCopiedWebhook(provider);
    toast.success("Webhook URL copied to clipboard");
    setTimeout(() => setCopiedWebhook(null), 2000);
  };

  if (loading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-36 w-full" />
        <Skeleton className="h-36 w-full" />
      </div>
    );
  }

  const anyConfigured = items.some((i) => i.enabled && i.configured);
  const activeMeta = PROVIDERS.find((p) => p.id === sheetProvider);
  const activeStatus = sheetProvider ? byId[sheetProvider] : undefined;

  // Primary webhook URL (if any configured)
  const defaultWebhook = items.find((i) => i.webhook_url)?.webhook_url;

  return (
    <div className="space-y-6 w-full max-w-5xl">
      {/* Header & BYOK Trust Callout */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h3 className="text-lg font-bold tracking-tight flex items-center gap-2">
            <CreditCard className="size-5 text-primary" />
            Payment Gateways & BYOK Settlement
          </h3>
          <p className="text-sm text-muted-foreground mt-1 max-w-2xl">
            Bring-Your-Own-Key (BYOK) architecture: Customer funds settle directly in your own merchant bank account.
            Syntropy never holds or touches operator revenues.
          </p>
        </div>

        <Badge
          variant="outline"
          className={cn(
            "text-[10px] uppercase font-bold tracking-wider px-2.5 py-1",
            anyConfigured
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
              : "border-amber-500/40 bg-amber-500/10 text-amber-500",
          )}
        >
          <span
            className={cn(
              "size-1.5 rounded-full mr-1.5 shrink-0",
              anyConfigured ? "bg-emerald-500" : "bg-amber-500 animate-pulse",
            )}
          />
          {anyConfigured ? "Portal Checkout Active" : "No Gateways Active"}
        </Badge>
      </div>

      {/* Universal Webhook Infrastructure Callout */}
      {defaultWebhook && (
        <div className="rounded-lg border border-primary/30 bg-primary/5 p-4 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Zap className="size-4 text-primary" />
              <span className="text-xs font-bold uppercase tracking-wider text-foreground">
                Automated Fulfillment Webhook
              </span>
            </div>
            <Button
              type="button"
              size="xs"
              variant="outline"
              onClick={() => void copyWebhook("global", defaultWebhook)}
            >
              {copiedWebhook === "global" ? (
                <Check className="size-3.5 text-emerald-500 mr-1" />
              ) : (
                <Copy className="size-3.5 mr-1" />
              )}
              Copy Webhook URL
            </Button>
          </div>
          <code className="block break-all rounded border border-border/80 bg-background/80 p-2.5 font-mono text-xs text-foreground select-all">
            {defaultWebhook}
          </code>
          <p className="text-[11px] text-muted-foreground">
            Paste this webhook endpoint in each provider dashboard. Syntropy Ledger verifies cryptographic signatures
            and immediately provisions RADIUS access when customer bank transfers or card payments succeed.
          </p>
        </div>
      )}

      {/* Gateway Adapters Grid */}
      <div className="space-y-3">
        {PROVIDERS.map((meta) => {
          const status = byId[meta.id];
          const isConnected = Boolean(status?.configured);
          const isLiveActive = status?.enabled && isConnected;
          const isTestActive = isConnected && status?.environment === "test";

          return (
            <Card
              key={meta.id}
              size="sm"
              className={cn(
                "transition-all duration-200 border",
                isLiveActive
                  ? "border-emerald-500/30 shadow-xs"
                  : isConnected
                    ? "border-border"
                    : "border-dashed border-border/80 bg-card/40",
              )}
            >
              <CardContent className="p-4 sm:p-5">
                <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
                  {/* Left Column: Icon + Identity + Rails */}
                  <div className="flex items-start gap-3.5 min-w-0 flex-1">
                    <div
                      className={cn(
                        "mt-1 flex size-10 shrink-0 items-center justify-center rounded-lg border",
                        isLiveActive
                          ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                          : isConnected
                            ? "border-primary/40 bg-primary/10 text-primary"
                            : "border-border bg-muted/40 text-muted-foreground",
                      )}
                    >
                      <CreditCard className="size-5" />
                    </div>

                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h4 className="text-base font-bold tracking-tight text-foreground">
                          {meta.name}
                        </h4>

                        {/* Status Badges */}
                        {isConnected ? (
                          <>
                            <Badge
                              variant="outline"
                              className={cn(
                                "font-mono text-[9px] font-bold uppercase",
                                status?.environment === "live"
                                  ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                                  : "border-amber-500/40 bg-amber-500/10 text-amber-500",
                              )}
                            >
                              {status?.environment === "live" ? "Production Live" : "Test Sandbox"}
                            </Badge>

                            <Badge
                              variant={status?.enabled ? "default" : "secondary"}
                              className="text-[9px] font-bold uppercase"
                            >
                              {status?.enabled ? "Checkout Active" : "Checkout Hidden"}
                            </Badge>
                          </>
                        ) : (
                          <Badge variant="outline" className="text-[9px] text-muted-foreground">
                            Not Connected
                          </Badge>
                        )}

                        {meta.popular && (
                          <Badge variant="secondary" className="text-[9px] bg-primary/10 text-primary border-primary/20">
                            Recommended
                          </Badge>
                        )}
                      </div>

                      <p className="text-xs text-muted-foreground line-clamp-1">
                        {meta.tagline}
                      </p>

                      {/* Payment Rails Supported */}
                      <div className="flex flex-wrap gap-1.5 pt-1">
                        {meta.rails.map((rail) => (
                          <span
                            key={rail}
                            className="inline-flex items-center rounded bg-muted/40 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
                          >
                            {rail}
                          </span>
                        ))}
                      </div>

                      {/* Configured Credentials Monospace Summary */}
                      {isConnected && (
                        <p className="font-mono text-[11px] text-muted-foreground pt-1">
                          Key: {getProviderSummary(status!)}
                        </p>
                      )}
                    </div>
                  </div>

                  {/* Right Column: Interactive Actions */}
                  <div className="flex shrink-0 flex-wrap items-center gap-2 sm:justify-end border-t border-border/40 pt-3 sm:border-0 sm:pt-0">
                    {isConnected && status?.webhook_url && (
                      <Button
                        type="button"
                        size="xs"
                        variant="ghost"
                        onClick={() => void copyWebhook(meta.id, status.webhook_url)}
                      >
                        {copiedWebhook === meta.id ? (
                          <Check className="size-3.5 text-emerald-500 mr-1" />
                        ) : (
                          <Copy className="size-3.5 mr-1" />
                        )}
                        Webhook
                      </Button>
                    )}

                    {isConnected && (
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        disabled={toggling === meta.id}
                        onClick={() => void toggle(meta.id, !status!.enabled)}
                      >
                        {toggling === meta.id ? (
                          <Loader2 className="size-3.5 animate-spin mr-1" />
                        ) : null}
                        {status?.enabled ? "Disable" : "Enable"}
                      </Button>
                    )}

                    <Button
                      type="button"
                      size="sm"
                      variant={isConnected ? "outline" : "default"}
                      onClick={() => openSheet(meta.id)}
                    >
                      <Settings2 className="size-3.5 mr-1" />
                      {isConnected ? "Manage Keys" : `Connect ${meta.name}`}
                    </Button>
                  </div>
                </div>
              </CardContent>
            </Card>
          );
        })}
      </div>

      {/* Slide-over Credential Drawer */}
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
        <SheetContent side="right" className="w-full sm:max-w-md overflow-y-auto">
          {activeMeta && (
            <>
              <SheetHeader>
                <div className="flex items-center gap-2">
                  <span className="flex size-7 items-center justify-center rounded-md bg-primary/10 text-primary">
                    <KeyRound className="size-4" />
                  </span>
                  <SheetTitle className="normal-case text-base font-bold tracking-tight">
                    {activeStatus?.configured ? "Rotate Keys — " : "Connect "}
                    {activeMeta.name}
                  </SheetTitle>
                </div>
                <SheetDescription className="text-xs">
                  Keys are stored with KMS AES-256 encryption. Secret keys are write-only and never redisplayed after saving.
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-col gap-5 px-6 py-4">
                {/* Environment Switcher */}
                <div className="space-y-1.5">
                  <Label className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Environment Mode
                  </Label>
                  <div className="grid grid-cols-2 gap-2">
                    {(["test", "live"] as const).map((env) => (
                      <button
                        key={env}
                        type="button"
                        className={cn(
                          "h-10 rounded-md border text-xs font-bold uppercase tracking-wider transition-all",
                          (form.environment || "test") === env
                            ? env === "live"
                              ? "border-emerald-500 bg-emerald-500 text-white shadow-xs"
                              : "border-primary bg-primary text-primary-foreground shadow-xs"
                            : "border-border bg-muted/20 text-muted-foreground hover:bg-muted/40",
                        )}
                        onClick={() => setForm((prev) => ({ ...prev, environment: env }))}
                      >
                        {env === "live" ? "Live Production" : "Test Sandbox"}
                      </button>
                    ))}
                  </div>
                  {form.environment === "live" ? (
                    <p className="text-[11px] text-emerald-500 flex items-center gap-1 font-medium">
                      <ShieldCheck className="size-3.5" />
                      Live payments will process real customer bank cards and transfers.
                    </p>
                  ) : (
                    <p className="text-[11px] text-amber-500 flex items-center gap-1 font-medium">
                      <AlertTriangle className="size-3.5" />
                      Sandbox mode — use test card numbers. Real cards will not be charged.
                    </p>
                  )}
                </div>

                {/* Webhook Instructions in Drawer */}
                {activeStatus?.webhook_url && (
                  <div className="rounded-lg border border-border bg-muted/20 p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <Label className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                        Gateway Webhook URL
                      </Label>
                      <Button
                        type="button"
                        size="icon-xs"
                        variant="ghost"
                        onClick={() => void copyWebhook(activeMeta.id, activeStatus.webhook_url)}
                      >
                        {copiedWebhook === activeMeta.id ? (
                          <Check className="size-3 text-emerald-500" />
                        ) : (
                          <Copy className="size-3" />
                        )}
                      </Button>
                    </div>
                    <code className="block break-all font-mono text-[10px] bg-background p-2 border border-border select-all">
                      {activeStatus.webhook_url}
                    </code>
                    <p className="text-[10px] text-muted-foreground">
                      Paste into {activeMeta.name} developer settings under Webhook URLs.
                    </p>
                  </div>
                )}

                {error && (
                  <Alert variant="destructive">
                    <AlertDescription className="text-xs">{error}</AlertDescription>
                  </Alert>
                )}

                {/* Field Inputs */}
                {activeMeta.fields.map((f) => (
                  <div key={f.key} className="space-y-1.5">
                    <Label htmlFor={`pay-${f.key}`} className="text-xs font-semibold">
                      {f.label}
                      {f.optional && (
                        <span className="ml-1 text-muted-foreground font-normal">(Optional)</span>
                      )}
                    </Label>
                    <div className="relative">
                      <Input
                        id={`pay-${f.key}`}
                        type={f.secret && !showSecret[f.key] ? "password" : "text"}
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
                        className="font-mono text-xs pr-10"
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
                    {f.helper && (
                      <p className="text-[11px] text-muted-foreground">{f.helper}</p>
                    )}
                  </div>
                ))}

                <a
                  href={activeMeta.docs}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 text-xs text-primary hover:underline pt-1 font-semibold"
                >
                  <span>Open {activeMeta.name} Developer Dashboard</span>
                  <ExternalLink className="size-3" />
                </a>
              </div>

              <SheetFooter className="gap-2 sm:gap-0 px-6 pb-6">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setSheetProvider(null)}
                >
                  Cancel
                </Button>
                <Button type="button" disabled={saving} onClick={() => void save()}>
                  {saving && <Loader2 className="size-4 animate-spin mr-1" />}
                  {activeStatus?.configured
                    ? "Rotate Keys"
                    : `Save & Connect ${activeMeta.name}`}
                </Button>
              </SheetFooter>
            </>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
