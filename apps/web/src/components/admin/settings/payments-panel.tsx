"use client";

import { useState } from "react";
import { Copy, ExternalLink, Eye, EyeOff, CreditCard } from "lucide-react";
import {
  authFetch,
  type PaymentProviderId,
  type PaymentProviderPublic,
} from "@/lib/api";
import { paymentEnvironment } from "@/lib/settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@/components/ui/sheet";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { settingsResponse, copySetting, loadProviders } from "./settings-api";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";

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
    description:
      "Standard checkout engine for Nigerian and West African hotspot networks.",
    rails: [
      "Cards (Visa/Mastercard/Verve)",
      "NIBSS Bank Transfer",
      "USSD",
      "Apple Pay",
    ],
    docs: "https://dashboard.paystack.com/#/settings/developer",
    popular: true,
    fields: [
      {
        key: "public_key",
        label: "Public Key",
        placeholder: "pk_test_xxxxxxxx or pk_live_xxxxxxxx",
        helper:
          "Found under Paystack Dashboard → Settings → API Keys & Webhooks.",
      },
      {
        key: "secret",
        label: "Secret Key",
        placeholder: "sk_test_xxxxxxxx or sk_live_xxxxxxxx",
        secret: true,
        helper:
          "Secret keys are stored encrypted and are not displayed after saving.",
      },
    ],
  },
  {
    id: "monnify",
    name: "Monnify",
    tagline: "Dynamic Virtual Accounts, Cards & USSD",
    description:
      "Moniepoint's payment gateway with high-conversion dynamic account transfers.",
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
    description:
      "Fast mobile checkout preferred by millions of digital wallet users in Nigeria.",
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
  {
    id: "nomba",
    name: "Nomba",
    tagline: "Cards, Bank Transfer, USSD, QR & MoMo",
    description:
      "Nigerian fintech checkout with multi-currency support and hosted payment pages.",
    rails: ["Card", "Bank Transfer", "USSD", "Nomba QR", "MoMo"],
    docs: "https://developer.nomba.com/",
    fields: [
      {
        key: "client_id",
        label: "Client ID",
        placeholder: "UUID from Nomba dashboard → API Keys",
      },
      {
        key: "secret_key",
        label: "Client Secret",
        placeholder: "Secret from Nomba dashboard → API Keys",
        secret: true,
      },
      {
        key: "account_id",
        label: "Account ID",
        placeholder: "Parent account UUID from Nomba dashboard",
      },
      {
        key: "signature_key",
        label: "Webhook Signature Key",
        placeholder: "From Nomba dashboard → Webhook Setup",
        secret: true,
      },
    ],
  },
];

export function PaymentsPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const resource = useSettingsResource(token, loadProviders);
  const [editing, setEditing] = useState<PaymentProviderId | null>(null);
  const [toggling, setToggling] = useState<string | null>(null);
  const [confirmDisable, setConfirmDisable] =
    useState<PaymentProviderPublic | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState("");
  useSettingsEdit(false, !!toggling);
  const items = resource.data ?? [];
  const update = (provider: PaymentProviderPublic) =>
    resource.setData([
      ...items.filter((item) => item.provider !== provider.provider),
      provider,
    ]);
  const toggle = async (provider: PaymentProviderPublic) => {
    if (toggling) return;
    setConfirmDisable(null);
    setToggling(provider.provider);
    setError(null);
    setMessage("");
    try {
      const updated = await settingsResponse<PaymentProviderPublic>(
        await authFetch(
          `/v1/orgs/me/payment-providers/${provider.provider}`,
          token,
          {
            method: "PATCH",
            body: JSON.stringify({ enabled: !provider.enabled }),
          },
        ),
      );
      update(updated);
      setMessage(
        `${PROVIDERS.find((meta) => meta.id === provider.provider)?.name ?? provider.provider} checkout ${provider.enabled ? "disabled" : "enabled"}.`,
      );
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Could not change checkout availability.",
      );
    } finally {
      setToggling(null);
    }
  };
  return (
    <SettingsSection
      title="Payment providers"
      description="Connect your merchant account to accept online payments. Payments settle through your provider; Syntropy stores the credentials used for checkout."
    >
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {error && (
        <p
          role="alert"
          className="rounded-none border border-destructive/40 p-4 text-sm text-destructive"
        >
          {error}
        </p>
      )}
      {message && (
        <p role="status" className="text-sm">
          {message}
        </p>
      )}
      {!resource.loading && !resource.error && (
        <div className="divide-y overflow-hidden rounded-none border">
          {PROVIDERS.map((meta) => {
            const status = items.find((item) => item.provider === meta.id);
            const lastLive =
              !!status?.enabled &&
              status.environment === "live" &&
              items.filter(
                (item) =>
                  item.enabled &&
                  item.configured &&
                  item.environment === "live",
              ).length === 1;
            return (
              <div
                key={meta.id}
                className="flex flex-wrap items-center justify-between gap-4 p-5"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <CreditCard
                    aria-hidden
                    className="mt-1 size-5 text-muted-foreground"
                  />
                  <div>
                    <h3 className="text-base font-semibold">{meta.name}</h3>
                    <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-sm text-muted-foreground">
                      <span>
                        {status?.configured
                          ? "Credentials stored"
                          : "Not configured"}
                      </span>
                      {status?.configured && (
                        <>
                          <span>
                            {status.environment === "live"
                              ? "Live mode"
                              : "Test mode"}
                          </span>
                          <span>
                            Checkout {status.enabled ? "enabled" : "disabled"}
                          </span>
                        </>
                      )}
                    </div>
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  {status?.configured && canWrite && (
                    <Button
                      variant="outline"
                      disabled={!!toggling}
                      onClick={() => {
                        if (lastLive) setConfirmDisable(status);
                        else void toggle(status);
                      }}
                    >
                      {toggling === meta.id
                        ? "Updating…"
                        : status.enabled
                          ? "Disable checkout"
                          : "Enable checkout"}
                    </Button>
                  )}
                  <Button
                    variant={
                      status?.configured || !canWrite ? "outline" : "default"
                    }
                    disabled={!!toggling}
                    onClick={() => setEditing(meta.id)}
                  >
                    {status?.configured || !canWrite ? "Manage" : "Configure"}
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}
      <p className="text-sm text-muted-foreground">
        Stored credentials do not verify payment processing or webhook delivery.
        Each provider has its own webhook URL.
      </p>
      {editing && (
        <ProviderEditor
          key={editing}
          meta={PROVIDERS.find((meta) => meta.id === editing)!}
          current={items.find((item) => item.provider === editing)}
          token={token}
          canWrite={canWrite}
          onClose={() => setEditing(null)}
          onSaved={update}
        />
      )}
      <Dialog
        open={!!confirmDisable}
        onOpenChange={(open) => {
          if (!open) setConfirmDisable(null);
        }}
      >
        <DialogContent className="settings-editor">
          <DialogHeader>
            <DialogTitle>Disable the last live provider?</DialogTitle>
            <DialogDescription>
              Guests will no longer have an enabled live payment provider for
              online checkout. Voucher redemption remains available.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmDisable(null)}>
              Keep enabled
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                if (confirmDisable) void toggle(confirmDisable);
              }}
            >
              Disable checkout
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </SettingsSection>
  );
}

function ProviderEditor({
  meta,
  current,
  token,
  canWrite,
  onClose,
  onSaved,
}: {
  meta: ProviderMetadata;
  current?: PaymentProviderPublic;
  token: string;
  canWrite: boolean;
  onClose: () => void;
  onSaved: (provider: PaymentProviderPublic) => void;
}) {
  const defaults = Object.fromEntries(
    meta.fields.map((field) => [
      field.key,
      !field.secret && typeof current?.public_config[field.key] === "string"
        ? String(current.public_config[field.key])
        : "",
    ]),
  );
  const [form, setForm] = useState(defaults);
  const [environment, setEnvironment] = useState(
    current?.environment === "live" ? "live" : "test",
  );
  const [replacing, setReplacing] = useState(!current?.configured);
  const [show, setShow] = useState<Record<string, boolean>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty =
    replacing &&
    (JSON.stringify(form) !== JSON.stringify(defaults) ||
      environment !== (current?.environment === "live" ? "live" : "test"));
  const request = useSettingsEdit(dirty, saving);
  const mode = paymentEnvironment(
    meta.id,
    form[meta.id === "monnify" ? "api_key" : "public_key"] || "",
    environment,
  );
  const save = async (event: React.FormEvent) => {
    event.preventDefault();
    if (saving || !canWrite) return;
    const invalid: Record<string, string> = {};
    const values = Object.fromEntries(
      Object.entries(form).map(([key, value]) => [key, value.trim()]),
    );
    meta.fields.forEach((field) => {
      if (!values[field.key] && !field.optional)
        invalid[field.key] = `Enter ${field.label.toLowerCase()}.`;
    });
    if (meta.id === "paystack") {
      if (!/^pk_(test|live)_/.test(values.public_key))
        invalid.public_key =
          "Use a public key starting with pk_test_ or pk_live_.";
      if (!/^sk_(test|live)_/.test(values.secret))
        invalid.secret = "Use a secret key starting with sk_test_ or sk_live_.";
      else if (values.public_key.split("_")[1] !== values.secret.split("_")[1])
        invalid.secret =
          "The public and secret keys must use the same environment.";
    }
    if (meta.id === "monnify" && !/^MK_(TEST|PROD)_/.test(values.api_key))
      invalid.api_key = "Use an API key starting with MK_TEST_ or MK_PROD_.";
    if (meta.id === "opay" && !/^OPAYPUB/.test(values.public_key))
      invalid.public_key = "Use an OPay public key starting with OPAYPUB.";
    if (meta.id === "nomba") {
      if (!/^[0-9a-fA-F-]{36}$/.test(values.client_id))
        invalid.client_id = "Enter a valid UUID Client ID.";
      if (!/^[0-9a-fA-F-]{36}$/.test(values.account_id))
        invalid.account_id = "Enter a valid UUID Account ID.";
    }
    setErrors(invalid);
    if (Object.keys(invalid).length) {
      document.getElementById(`provider-${Object.keys(invalid)[0]}`)?.focus();
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const provider = await settingsResponse<PaymentProviderPublic>(
        await authFetch(`/v1/orgs/me/payment-providers/${meta.id}`, token, {
          method: "PUT",
          body: JSON.stringify({
            ...values,
            environment: mode,
            enabled: current?.enabled ?? true,
          }),
        }),
      );
      onSaved(provider);
      setForm(
        Object.fromEntries(
          meta.fields.map((field) => [
            field.key,
            field.secret ? "" : String(provider.public_config[field.key] ?? ""),
          ]),
        ),
      );
      setReplacing(false);
      setSaved(true);
      setShow({});
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Could not save these credentials.",
      );
    } finally {
      setSaving(false);
    }
  };
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) request(onClose);
      }}
    >
      <SheetContent className="settings-editor w-full overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{meta.name}</SheetTitle>
          <SheetDescription>
            {current?.configured
              ? "Manage checkout credentials and webhook setup."
              : "Enter your merchant credentials to configure this provider."}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-6 px-6 pb-6">
          {saved && (
            <p role="status" className="text-sm">
              Credentials saved. Complete webhook setup in your provider
              dashboard.
            </p>
          )}
          {current?.webhook_url && (
            <div className="space-y-3 rounded-none border p-4">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-sm font-medium">{meta.name} webhook URL</h3>
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label={`Copy ${meta.name} webhook URL`}
                  onClick={() =>
                    void copySetting(
                      current.webhook_url!,
                      `${meta.name} webhook URL`,
                    )
                  }
                >
                  <Copy className="size-4" />
                </Button>
              </div>
              <code className="block break-all text-sm">
                {current.webhook_url}
              </code>
              <p className="text-sm text-muted-foreground">
                Paste this URL only in your {meta.name} developer settings.
              </p>
            </div>
          )}
          <a
            href={meta.docs}
            target="_blank"
            rel="noreferrer"
            className="inline-flex min-h-11 items-center gap-2 text-sm font-medium underline underline-offset-4"
          >
            Open {meta.name} dashboard
            <ExternalLink className="size-4" />
          </a>
          {!replacing && canWrite && (
            <div className="space-y-3 border-t pt-5">
              <h3 className="text-base font-medium">Replace credentials</h3>
              <p className="text-sm text-muted-foreground">
                You will need a complete set of keys, including a new secret
                key. Existing secrets cannot be displayed.
              </p>
              <Button
                variant="outline"
                onClick={() => {
                  setReplacing(true);
                  setSaved(false);
                }}
              >
                Replace credentials
              </Button>
            </div>
          )}
          {replacing && canWrite && (
            <form onSubmit={save} className="space-y-6">
              <fieldset disabled={saving} className="space-y-5">
                {meta.fields.map((field) => (
                  <div key={field.key} className="space-y-2">
                    <Label htmlFor={`provider-${field.key}`}>
                      {field.label}
                    </Label>
                    <div className="flex gap-2">
                      <Input
                        id={`provider-${field.key}`}
                        type={
                          field.secret && !show[field.key] ? "password" : "text"
                        }
                        autoComplete="off"
                        spellCheck={false}
                        value={form[field.key] || ""}
                        onChange={(event) =>
                          setForm({ ...form, [field.key]: event.target.value })
                        }
                        placeholder={field.placeholder}
                        aria-invalid={!!errors[field.key]}
                        aria-describedby={`provider-${field.key}-help provider-${field.key}-error`}
                        className="font-mono"
                      />
                      {field.secret && (
                        <Button
                          type="button"
                          size="icon"
                          variant="outline"
                          aria-label={`${show[field.key] ? "Hide" : "Show"} ${field.label.toLowerCase()}`}
                          onClick={() =>
                            setShow({ ...show, [field.key]: !show[field.key] })
                          }
                        >
                          {show[field.key] ? (
                            <EyeOff className="size-4" />
                          ) : (
                            <Eye className="size-4" />
                          )}
                        </Button>
                      )}
                    </div>
                    <p
                      id={`provider-${field.key}-help`}
                      className="text-sm text-muted-foreground"
                    >
                      {field.helper}
                    </p>
                    <p
                      id={`provider-${field.key}-error`}
                      className="text-sm text-destructive"
                    >
                      {errors[field.key]}
                    </p>
                  </div>
                ))}
                <div className="space-y-2">
                  <Label htmlFor="provider-environment">Environment</Label>
                  {meta.id === "opay" ? (
                    <select
                      id="provider-environment"
                      value={environment}
                      onChange={(event) => setEnvironment(event.target.value)}
                      className="h-11 w-full rounded-none border bg-background px-3 text-base"
                    >
                      <option value="test">Test mode</option>
                      <option value="live">Live mode</option>
                    </select>
                  ) : (
                    <p id="provider-environment" className="text-sm">
                      {mode === "live" ? "Live mode" : "Test mode"} · determined
                      by your key prefix
                    </p>
                  )}
                  <p className="text-sm text-muted-foreground">
                    {mode === "live"
                      ? "Live mode can process real customer payments."
                      : "Test credentials do not establish live checkout."}
                  </p>
                </div>
              </fieldset>
              <SettingsSaveBar
                dirty={dirty}
                saving={saving}
                error={error}
                label={
                  current?.configured
                    ? "Replace credentials"
                    : "Save credentials"
                }
                onDiscard={() => {
                  setForm(defaults);
                  setEnvironment(
                    current?.environment === "live" ? "live" : "test",
                  );
                  setErrors({});
                  setError(null);
                }}
              />
            </form>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
