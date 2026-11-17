"use client";

import { useCallback, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import Link from "next/link";
import Script from "next/script";
import { ArrowLeft, CheckCircle2, Loader2, MailCheck } from "lucide-react";
import { apiBase } from "@/lib/api";
import {
  BUSINESS_TYPES,
  COMPANY_FIELDS,
  CONTACT_FIELDS,
  HEARD_FROM,
  NIGERIA_STATES,
  ROUTER_BUCKETS,
  SITE_BUCKETS,
  companyStepSchema,
  contactStepSchema,
  fieldErrors,
  orderedErrors,
  readSubmitResponse,
  type FieldErrors,
  type RegistrationConfig,
} from "@/lib/registration";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type Values = {
  company_name: string;
  business_type: string;
  state: string;
  city: string;
  expected_sites: string;
  expected_routers: string;
  contact_name: string;
  email: string;
  phone: string;
  heard_from: string;
  notes: string;
  consent: boolean;
  marketing_opt_in: boolean;
  website: string;
};

const empty: Values = {
  company_name: "",
  business_type: "",
  state: "",
  city: "",
  expected_sites: "",
  expected_routers: "",
  contact_name: "",
  email: "",
  phone: "",
  heard_from: "",
  notes: "",
  consent: false,
  marketing_opt_in: false,
  website: "",
};

type Phase =
  | { kind: "loading" }
  | { kind: "closed" }
  | { kind: "unavailable" }
  | { kind: "form" }
  | { kind: "done"; next: "verify_email" | "review"; email: string };

declare global {
  interface Window {
    turnstile?: {
      render: (el: HTMLElement, opts: Record<string, unknown>) => string;
      reset: (id?: string) => void;
      remove: (id?: string) => void;
    };
  }
}

const LABELS: Record<string, string> = {
  company_name: "Company name",
  business_type: "Type of business",
  state: "State",
  city: "City or town",
  expected_sites: "Number of locations",
  expected_routers: "Number of routers",
  contact_name: "Your full name",
  email: "Work email",
  phone: "Mobile number",
  heard_from: "How did you hear about us? (optional)",
  notes: "Anything else we should know? (optional)",
  consent: "Privacy notice",
};

async function loadConfig(): Promise<RegistrationConfig | "closed" | "error"> {
  try {
    const res = await fetch(`${apiBase()}/v1/public/registrations/config`, { cache: "no-store" });
    if (res.status === 404) return "closed";
    if (!res.ok) return "error";
    return (await res.json()) as RegistrationConfig;
  } catch {
    return "error";
  }
}

export default function RegisterPage() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [config, setConfig] = useState<RegistrationConfig | null>(null);
  const [step, setStep] = useState<1 | 2>(1);
  const [values, setValues] = useState<Values>(empty);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [turnstileToken, setTurnstileToken] = useState("");
  const [turnstileReady, setTurnstileReady] = useState(false);
  const summaryRef = useRef<HTMLDivElement>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const widgetRef = useRef<HTMLDivElement>(null);
  const widgetId = useRef<string | null>(null);

  const refreshConfig = useCallback(async () => {
    const cfg = await loadConfig();
    if (cfg === "closed") setPhase({ kind: "closed" });
    else if (cfg === "error") setPhase({ kind: "unavailable" });
    else {
      setConfig(cfg);
      setPhase((p) => (p.kind === "loading" || p.kind === "unavailable" ? { kind: "form" } : p));
    }
    return cfg;
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch-on-mount, loads the signed form token
    void refreshConfig();
  }, [refreshConfig]);

  const errorList = orderedErrors(errors, step === 1 ? COMPANY_FIELDS : CONTACT_FIELDS);

  // GOV.UK pattern: prefix the title so screen readers hear it first, move
  // focus to the summary after a failed submit.
  useEffect(() => {
    const base = step === 1 ? "Register your company" : "Your contact details";
    document.title = `${errorList.length || banner ? "Error: " : ""}${base} · Syntropy`;
  }, [errorList.length, banner, step]);

  useEffect(() => {
    if (errorList.length > 0 || banner) summaryRef.current?.focus();
  }, [errors, banner, errorList.length]);

  // Turnstile renders on step 2 only, when the deployment configured it.
  useEffect(() => {
    const siteKey = config?.turnstile_site_key;
    if (!siteKey || step !== 2 || !turnstileReady || !widgetRef.current || !window.turnstile) return;
    if (widgetId.current) return;
    widgetId.current = window.turnstile.render(widgetRef.current, {
      sitekey: siteKey,
      action: "register",
      callback: (token: string) => setTurnstileToken(token),
      "expired-callback": () => setTurnstileToken(""),
      "error-callback": () => setTurnstileToken(""),
    });
    return () => {
      if (widgetId.current && window.turnstile) window.turnstile.remove(widgetId.current);
      widgetId.current = null;
    };
  }, [config?.turnstile_site_key, step, turnstileReady]);

  function set<K extends keyof Values>(key: K, value: Values[K]) {
    setValues((v) => ({ ...v, [key]: value }));
  }

  function continueToContact(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBanner(null);
    const parsed = companyStepSchema.safeParse(values);
    if (!parsed.success) {
      setErrors(fieldErrors(parsed.error.issues));
      return;
    }
    setErrors({});
    setStep(2);
    requestAnimationFrame(() => headingRef.current?.focus());
  }

  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setBanner(null);
    const first = companyStepSchema.safeParse(values);
    if (!first.success) {
      setErrors(fieldErrors(first.error.issues));
      setStep(1);
      return;
    }
    const second = contactStepSchema.safeParse(values);
    if (!second.success) {
      setErrors(fieldErrors(second.error.issues));
      return;
    }
    if (config?.turnstile_site_key && !turnstileToken) {
      setErrors({});
      setBanner("Complete the security check below, then send your application.");
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      const payload = {
        ...first.data,
        contact_name: second.data.contact_name,
        email: second.data.email,
        phone: second.data.phone,
        heard_from: second.data.heard_from ?? "",
        notes: second.data.notes ?? "",
        consent: true,
        marketing_opt_in: values.marketing_opt_in,
        website: values.website,
        form_token: config?.form_token ?? "",
        turnstile_token: turnstileToken,
      };
      const res = await fetch(`${apiBase()}/v1/public/registrations`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      const body = await res.json().catch(() => null);
      const outcome = readSubmitResponse(res.status, body);
      switch (outcome.kind) {
        case "accepted":
          setPhase({ kind: "done", next: outcome.next, email: second.data.email });
          requestAnimationFrame(() => headingRef.current?.focus());
          return;
        case "invalid": {
          setErrors(outcome.fields);
          const companyError = COMPANY_FIELDS.some((f) => outcome.fields[f]);
          if (companyError) setStep(1);
          return;
        }
        case "expired":
          await refreshConfig();
          setBanner("The form timed out. Your answers are still here. Check them and send again.");
          return;
        case "challenge":
          if (widgetId.current && window.turnstile) window.turnstile.reset(widgetId.current);
          setTurnstileToken("");
          setBanner("We couldn't confirm you're a person. Complete the security check and send again.");
          return;
        case "throttled":
          setBanner("Too many attempts from this network. Wait an hour and try again.");
          return;
        default:
          setBanner(outcome.message);
      }
    } catch {
      setBanner("We couldn't reach Syntropy. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  if (phase.kind === "loading") {
    return (
      <AuthShell title="Register your company">
        <p className="flex items-center gap-2 text-sm text-muted-foreground" role="status">
          <Loader2 className="size-4 animate-spin" aria-hidden /> Loading the form…
        </p>
      </AuthShell>
    );
  }

  if (phase.kind === "closed") {
    return (
      <AuthShell title="Registration isn't open yet" description="We're onboarding new companies directly for now.">
        <div className="space-y-4 text-sm">
          <p>
            If our team gave you an activation code, you can{" "}
            <Link href="/get-started" className="text-primary underline underline-offset-4">
              set up your workspace with it
            </Link>
            . Already have an account?{" "}
            <Link href="/login" className="text-primary underline underline-offset-4">
              Sign in
            </Link>
            .
          </p>
        </div>
      </AuthShell>
    );
  }

  if (phase.kind === "unavailable") {
    return (
      <AuthShell title="Register your company">
        <Alert variant="destructive">
          <AlertTitle>The form couldn&apos;t load</AlertTitle>
          <AlertDescription>Check your connection and try again.</AlertDescription>
        </Alert>
        <Button className="mt-4" onClick={() => void refreshConfig()}>
          Try again
        </Button>
      </AuthShell>
    );
  }

  if (phase.kind === "done") {
    return (
      <AuthShell title="Application received">
        <div className="space-y-4" aria-live="polite">
          <h2 ref={headingRef} tabIndex={-1} className="flex items-center gap-2 text-lg font-semibold outline-none">
            {phase.next === "verify_email" ? (
              <MailCheck className="size-5 text-primary" aria-hidden />
            ) : (
              <CheckCircle2 className="size-5 text-primary" aria-hidden />
            )}
            {phase.next === "verify_email" ? "Check your email" : "Thanks for applying"}
          </h2>
          {phase.next === "verify_email" ? (
            <>
              <p className="text-sm">
                If the details are valid, we&apos;ve sent a link to <strong>{phase.email}</strong>. Open it to
                confirm your email. The link expires in 24 hours.
              </p>
              <p className="text-sm text-muted-foreground">
                Our team reviews your application after you confirm, usually within one business day. Can&apos;t
                find the email? Check your spam folder, or send the form again later to get a new link.
              </p>
            </>
          ) : (
            <p className="text-sm">
              Our team will review your application and contact you at <strong>{phase.email}</strong> or by phone,
              usually within one business day.
            </p>
          )}
          <Link href="/" className={cn(buttonVariants({ variant: "secondary" }), "w-full justify-center")}>
            Back to home
          </Link>
        </div>
      </AuthShell>
    );
  }

  const stepTitle = step === 1 ? "About your company" : "Your contact details";

  return (
    <AuthShell
      title="Register your company"
      description="Tell us about your Wi-Fi business. We review every application before setting up an account."
    >
      {config?.turnstile_site_key ? (
        <Script
          src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit"
          strategy="afterInteractive"
          onReady={() => setTurnstileReady(true)}
        />
      ) : null}
      <div className="space-y-5">
        {step === 2 ? (
          <button
            type="button"
            className="inline-flex min-h-9 items-center gap-1 text-sm text-primary underline-offset-4 hover:underline"
            onClick={() => {
              setErrors({});
              setBanner(null);
              setStep(1);
            }}
          >
            <ArrowLeft className="size-4" aria-hidden /> Back
          </button>
        ) : null}
        <div>
          <p className="font-mono text-xs uppercase tracking-wider text-muted-foreground">Step {step} of 2</p>
          <h2 ref={headingRef} tabIndex={-1} className="text-lg font-semibold outline-none">
            {stepTitle}
          </h2>
        </div>

        {errorList.length > 0 || banner ? (
          <div
            ref={summaryRef}
            tabIndex={-1}
            role="alert"
            aria-labelledby="error-summary-title"
            className="border-l-4 border-destructive bg-destructive/5 p-4 outline-none"
          >
            <h3 id="error-summary-title" className="text-sm font-semibold">
              There is a problem
            </h3>
            {banner ? <p className="mt-1 text-sm">{banner}</p> : null}
            {errorList.length > 0 ? (
              <ul className="mt-2 list-none space-y-1 text-sm">
                {errorList.map((e) => (
                  <li key={e.field}>
                    <a
                      href={`#${e.field}`}
                      className="text-destructive underline underline-offset-4"
                      onClick={(ev) => {
                        ev.preventDefault();
                        document.getElementById(e.field)?.focus();
                      }}
                    >
                      {e.message}
                    </a>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        ) : null}

        {step === 1 ? (
          <form onSubmit={continueToContact} noValidate className="space-y-5">
            <TextField id="company_name" value={values.company_name} error={errors.company_name}
              autoComplete="organization" onChange={(v) => set("company_name", v)}
              hint="The name customers know you by" />
            <SelectField id="business_type" value={values.business_type} error={errors.business_type}
              onChange={(v) => set("business_type", v)} options={BUSINESS_TYPES} />
            <div className="grid gap-5 sm:grid-cols-2">
              <SelectField id="state" value={values.state} error={errors.state} autoComplete="address-level1"
                onChange={(v) => set("state", v)} options={NIGERIA_STATES.map((s) => ({ value: s, label: s }))} />
              <TextField id="city" value={values.city} error={errors.city} autoComplete="address-level2"
                onChange={(v) => set("city", v)} />
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <SelectField id="expected_sites" value={values.expected_sites} error={errors.expected_sites}
                onChange={(v) => set("expected_sites", v)} options={SITE_BUCKETS}
                hint="Places where you'll offer Wi-Fi" />
              <SelectField id="expected_routers" value={values.expected_routers} error={errors.expected_routers}
                onChange={(v) => set("expected_routers", v)} options={ROUTER_BUCKETS}
                hint="A best guess is fine" />
            </div>
            <Button type="submit" className="h-11 w-full sm:w-auto">
              Continue
            </Button>
          </form>
        ) : (
          <form onSubmit={send} noValidate className="space-y-5">
            <TextField id="contact_name" value={values.contact_name} error={errors.contact_name}
              autoComplete="name" onChange={(v) => set("contact_name", v)} />
            <TextField id="email" type="email" value={values.email} error={errors.email} autoComplete="email"
              inputMode="email" spellCheck={false} onChange={(v) => set("email", v)}
              hint={config?.email_verification ? "We'll send a link to confirm it" : "We'll use this to contact you"} />
            <TextField id="phone" type="tel" value={values.phone} error={errors.phone} autoComplete="tel"
              inputMode="tel" onChange={(v) => set("phone", v)} hint="For example, 0803 123 4567" />
            <SelectField id="heard_from" value={values.heard_from} error={errors.heard_from}
              onChange={(v) => set("heard_from", v)} options={HEARD_FROM} optional />
            <TextAreaField id="notes" value={values.notes} error={errors.notes}
              onChange={(v) => set("notes", v)} max={1000} />

            {/* Honeypot: hidden from people and assistive tech, bots fill it in. */}
            <div aria-hidden="true" className="absolute -left-[9999px] h-px w-px overflow-hidden">
              <label htmlFor="website">Website</label>
              <input id="website" name="website" type="text" tabIndex={-1} autoComplete="off"
                value={values.website} onChange={(e) => set("website", e.target.value)} />
            </div>

            <fieldset className="space-y-3">
              <legend className="sr-only">Privacy</legend>
              <CheckField id="consent" checked={values.consent} error={errors.consent}
                onChange={(v) => set("consent", v)}>
                I agree that Syntropy may use these details to review my application and contact me about it, as
                described in the{" "}
                <a href={config?.privacy_url || "/privacy"} target="_blank" rel="noopener noreferrer"
                  className="text-primary underline underline-offset-4">
                  privacy notice
                </a>
                {config?.terms_url ? (
                  <>
                    {" "}and the{" "}
                    <a href={config.terms_url} target="_blank" rel="noopener noreferrer"
                      className="text-primary underline underline-offset-4">
                      terms of service
                    </a>
                  </>
                ) : null}
                .
              </CheckField>
              <CheckField id="marketing_opt_in" checked={values.marketing_opt_in}
                onChange={(v) => set("marketing_opt_in", v)}>
                Send me occasional product news by email (optional). You can stop these at any time.
              </CheckField>
            </fieldset>

            {config?.turnstile_site_key ? <div ref={widgetRef} className="min-h-16" /> : null}

            <Button type="submit" className="h-11 w-full sm:w-auto" disabled={busy}>
              {busy ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
              {busy ? "Sending…" : "Send application"}
            </Button>
          </form>
        )}

        <p className="text-sm text-muted-foreground">
          Already have an account?{" "}
          <Link href="/login" className="text-primary underline underline-offset-4">
            Sign in
          </Link>
        </p>
      </div>
    </AuthShell>
  );
}

function FieldShell({
  id,
  error,
  hint,
  children,
  optional,
}: {
  id: string;
  error?: string;
  hint?: string;
  optional?: boolean;
  children: ReactNode;
}) {
  const label = LABELS[id] ?? id;
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-sm font-medium">
        {label}
        {optional && !label.includes("(optional)") ? " (optional)" : ""}
      </label>
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-error`} className="text-sm font-medium text-destructive">
          <span className="sr-only">Error: </span>
          {error}
        </p>
      ) : null}
      {children}
    </div>
  );
}

function describedBy(id: string, hint?: string, error?: string) {
  return [hint ? `${id}-hint` : "", error ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined;
}

function TextField({
  id,
  value,
  onChange,
  error,
  hint,
  type = "text",
  autoComplete,
  inputMode,
  spellCheck,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  hint?: string;
  type?: string;
  autoComplete?: string;
  inputMode?: "email" | "tel" | "text";
  spellCheck?: boolean;
}) {
  return (
    <FieldShell id={id} error={error} hint={hint}>
      <Input
        id={id}
        name={id}
        type={type}
        value={value}
        autoComplete={autoComplete}
        inputMode={inputMode}
        spellCheck={spellCheck}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(id, hint, error)}
        onChange={(e) => onChange(e.target.value)}
        className="h-11"
      />
    </FieldShell>
  );
}

function SelectField({
  id,
  value,
  onChange,
  options,
  error,
  hint,
  optional,
  autoComplete,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  options: readonly { value: string; label: string }[];
  error?: string;
  hint?: string;
  optional?: boolean;
  autoComplete?: string;
}) {
  return (
    <FieldShell id={id} error={error} hint={hint} optional={optional}>
      <select
        id={id}
        name={id}
        value={value}
        autoComplete={autoComplete}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(id, hint, error)}
        onChange={(e) => onChange(e.target.value)}
        className={cn(
          "h-11 w-full rounded-md border border-input bg-background px-3 text-base md:text-sm",
          error && "border-destructive",
        )}
      >
        <option value="">{optional ? "Prefer not to say" : "Select an option"}</option>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </FieldShell>
  );
}

function TextAreaField({
  id,
  value,
  onChange,
  error,
  max,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  max: number;
}) {
  const countId = useId();
  const left = max - value.length;
  return (
    <FieldShell id={id} error={error}>
      <textarea
        id={id}
        name={id}
        rows={3}
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={[describedBy(id, undefined, error), countId].filter(Boolean).join(" ")}
        onChange={(e) => onChange(e.target.value)}
        className={cn(
          "w-full rounded-md border border-input bg-background px-3 py-2 text-base md:text-sm",
          error && "border-destructive",
        )}
      />
      <p id={countId} className={cn("text-xs", left < 0 ? "text-destructive" : "text-muted-foreground")} aria-live="polite">
        {left >= 0 ? `${left} characters remaining` : `${-left} characters too many`}
      </p>
    </FieldShell>
  );
}

function CheckField({
  id,
  checked,
  onChange,
  error,
  children,
}: {
  id: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  error?: string;
  children: ReactNode;
}) {
  return (
    <div className="grid gap-1">
      {error ? (
        <p id={`${id}-error`} className="text-sm font-medium text-destructive">
          <span className="sr-only">Error: </span>
          {error}
        </p>
      ) : null}
      <div className="flex items-start gap-3">
        <input
          id={id}
          name={id}
          type="checkbox"
          checked={checked}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          onChange={(e) => onChange(e.target.checked)}
          className="mt-0.5 size-5 shrink-0 accent-primary"
        />
        <label htmlFor={id} className="text-sm leading-snug">
          {children}
        </label>
      </div>
    </div>
  );
}
