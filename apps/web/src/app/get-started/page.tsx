"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  Building2,
  Check,
  CheckCircle2,
  ClipboardPaste,
  Globe2,
  Loader2,
  Lock,
  Mail,
  MapPin,
  Phone,
  Rocket,
  ShieldCheck,
  Sparkles,
  Ticket,
  User,
} from "lucide-react";
import { toast } from "sonner";
import {
  activateOrganization,
  apiBase,
  fetchOnboardingPlans,
  fetchSignupState,
  formatNaira,
  validateActivationCode,
  type OnboardingPlan,
  type SignupState,
} from "@/lib/api";
import {
  activationCodeSchema,
  getStartedSchema,
  type GetStartedValues,
} from "@/lib/validation/onboarding";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { cn } from "@/lib/utils";
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

type OnboardingStep = "account" | "plan" | "venue";

const fallbackPlans: OnboardingPlan[] = [
  {
    id: "starter",
    code: "starter-monthly",
    name: "Starter",
    interval: "monthly",
    amount_kobo: 2500000,
    currency: "NGN",
    max_sites: 1,
    max_routers: 2,
    trial_days: 14,
    features: [
      "1 site included",
      "Up to 2 routers",
      "14-day full access free trial",
      "Voucher sales & captive portal",
      "Real-time accounting & analytics",
    ],
  },
  {
    id: "growth",
    code: "growth-monthly",
    name: "Growth",
    interval: "monthly",
    amount_kobo: 7500000,
    currency: "NGN",
    max_sites: 5,
    max_routers: 10,
    trial_days: 14,
    features: [
      "Up to 5 sites",
      "Up to 10 routers",
      "14-day full access free trial",
      "Multi-venue roaming & clustering",
      "Automated finance settlement",
    ],
  },
  {
    id: "scale",
    code: "scale-monthly",
    name: "Scale",
    interval: "monthly",
    amount_kobo: 18000000,
    currency: "NGN",
    max_sites: 20,
    max_routers: 50,
    trial_days: 14,
    features: [
      "Up to 20 sites",
      "Up to 50 routers",
      "14-day full access free trial",
      "Dedicated bandwidth accounting",
      "Priority API rate limits",
    ],
  },
  {
    id: "enterprise",
    code: "enterprise-monthly",
    name: "Enterprise",
    interval: "monthly",
    amount_kobo: 50000000,
    currency: "NGN",
    max_sites: 100,
    max_routers: 250,
    trial_days: 14,
    features: [
      "Up to 100 sites",
      "Up to 250 routers",
      "14-day full access free trial",
      "Custom RADIUS edge clustering",
      "24/7 SLA & platform support",
    ],
  },
];

export default function GetStartedPage() {
  const router = useRouter();
  const [currentStep, setCurrentStep] = useState<OnboardingStep>("account");
  const [error, setError] = useState<string | null>(null);
  const [signup, setSignup] = useState<SignupState | null>(null);
  const [activationCode, setActivationCode] = useState<string | null>(null);
  const [codeNote, setCodeNote] = useState<string>("");
  const [plans, setPlans] = useState<OnboardingPlan[]>(fallbackPlans);
  const [loadingPlans, setLoadingPlans] = useState(true);

  const form = useForm<GetStartedValues>({
    resolver: zodResolver(getStartedSchema),
    defaultValues: {
      org_name: "",
      owner_name: "",
      phone: "",
      email: "",
      password: "",
      country: "NG",
      currency: "NGN",
      first_site_name: "",
      plan_code: "starter-monthly",
    },
  });

  const selectedPlanCode = form.watch("plan_code");
  const selectedPlan =
    plans.find((p) => p.code === selectedPlanCode) || plans[0] || fallbackPlans[0];

  useEffect(() => {
    let active = true;
    void fetchSignupState().then((state) => {
      if (active) setSignup(state);
    });
    void fetchOnboardingPlans().then((catalog) => {
      if (active) {
        if (catalog.length > 0) {
          setPlans(catalog);
        }
        setLoadingPlans(false);
      }
    });
    return () => {
      active = false;
    };
  }, []);

  const handleNextFromAccount = async () => {
    setError(null);
    const valid = await form.trigger([
      "org_name",
      "owner_name",
      "email",
      "password",
    ]);
    if (valid) {
      setCurrentStep("plan");
    }
  };

  const handleNextFromPlan = () => {
    setError(null);
    setCurrentStep("venue");
  };

  const submit = async (values: GetStartedValues) => {
    setError(null);
    if (!signup?.signup_enabled) {
      if (!activationCode) {
        setError("Enter your activation code first.");
        return;
      }
      try {
        const res = await activateOrganization({
          code: activationCode,
          owner_name: values.owner_name,
          email: values.email,
          phone: values.phone || undefined,
          password: values.password,
          org_name: values.org_name,
          country: values.country,
          currency: values.currency,
          first_site_name: values.first_site_name || undefined,
          plan_code: values.plan_code,
        });
        const q = new URLSearchParams({ job: res.job_id });
        if (res.complete_token) q.set("c", res.complete_token);
        router.push(`/onboarding/provisioning?${q.toString()}`);
      } catch (e) {
        const code = (e as Error & { code?: string }).code;
        setError(
          code === "ACTIVATION_INVALID"
            ? "Your activation code could not be used (invalid, expired, or already redeemed). Ask us for a fresh one."
            : e instanceof Error
              ? e.message
              : "Could not create organization",
        );
      }
      return;
    }
    try {
      const res = await fetch(`${apiBase()}/v1/onboarding/organizations`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          owner_name: values.owner_name,
          email: values.email,
          phone: values.phone,
          password: values.password,
          org_name: values.org_name,
          country: values.country,
          currency: values.currency,
          first_site_name: values.first_site_name || undefined,
          plan_code: values.plan_code,
        }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(
          body.error?.message ||
            body.message ||
            `Could not create organization (${res.status})`,
        );
        return;
      }
      const jobId = body.job_id as string;
      const complete = (body.complete_token as string) || "";
      const q = new URLSearchParams({ job: jobId });
      if (complete) q.set("c", complete);
      router.push(`/onboarding/provisioning?${q.toString()}`);
    } catch {
      setError("Network error. Is the API running?");
    }
  };

  if (signup === null) {
    return (
      <AuthShell
        title="Create your organization"
        description="Checking whether self-serve setup is available…"
      >
        <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" />
      </AuthShell>
    );
  }

  if (!signup.signup_enabled && activationCode === null) {
    return (
      <ActivationCodeStep
        registrationEnabled={signup.registration_enabled}
        onValidated={(code, note) => {
          setActivationCode(code);
          setCodeNote(note);
          setError(null);
        }}
      />
    );
  }

  const activationBanner =
    !signup.signup_enabled && activationCode !== null ? (
      <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/40 px-3.5 py-2.5">
        <div className="min-w-0">
          <p className="flex items-center gap-1.5 text-xs font-semibold text-foreground">
            <Ticket className="size-3.5 shrink-0 text-primary" aria-hidden />
            <span className="font-mono">{activationCode}</span>
          </p>
          {codeNote && (
            <p className="truncate text-xs text-muted-foreground">{codeNote}</p>
          )}
        </div>
        <button
          type="button"
          onClick={() => {
            setActivationCode(null);
            setCodeNote("");
          }}
          className="shrink-0 text-xs font-semibold uppercase tracking-wider text-muted-foreground hover:text-foreground"
        >
          Change
        </button>
      </div>
    ) : null;

  return (
    <AuthShell
      title={
        currentStep === "account"
          ? "Create your organization"
          : currentStep === "plan"
            ? "Choose your SaaS plan"
            : "Configure your initial venue"
      }
      description={
        currentStep === "account"
          ? "Step 1 of 3: Enter your business credentials and administrative account details."
          : currentStep === "plan"
            ? "Step 2 of 3: All plans include a 14-day full access free trial. No card required today."
            : "Step 3 of 3: Set up your first location and confirm your workspace settings."
      }
      contentClassName={currentStep === "plan" ? "max-w-3xl" : "max-w-xl"}
    >
      <div className="space-y-6">
        {/* Step indicator header */}
        <div className="space-y-2">
          <div className="grid grid-cols-3 gap-2">
            <button
              type="button"
              onClick={() => setCurrentStep("account")}
              className={cn(
                "group flex flex-col items-center rounded-lg border p-2 text-left transition-colors",
                currentStep === "account"
                  ? "border-primary bg-primary/5 text-primary"
                  : "border-border/60 text-muted-foreground hover:border-border",
              )}
            >
              <div className="flex items-center gap-1.5 text-xs font-medium">
                <span className="flex size-4 items-center justify-center rounded-full bg-primary/10 text-[10px] font-bold">
                  1
                </span>
                <span>Account</span>
              </div>
            </button>
            <button
              type="button"
              onClick={handleNextFromAccount}
              className={cn(
                "group flex flex-col items-center rounded-lg border p-2 text-left transition-colors",
                currentStep === "plan"
                  ? "border-primary bg-primary/5 text-primary"
                  : "border-border/60 text-muted-foreground hover:border-border",
              )}
            >
              <div className="flex items-center gap-1.5 text-xs font-medium">
                <span className="flex size-4 items-center justify-center rounded-full bg-primary/10 text-[10px] font-bold">
                  2
                </span>
                <span>Select Plan</span>
              </div>
            </button>
            <button
              type="button"
              onClick={() => {
                if (form.getValues("org_name") && form.getValues("email")) {
                  setCurrentStep("venue");
                }
              }}
              className={cn(
                "group flex flex-col items-center rounded-lg border p-2 text-left transition-colors",
                currentStep === "venue"
                  ? "border-primary bg-primary/5 text-primary"
                  : "border-border/60 text-muted-foreground hover:border-border",
              )}
            >
              <div className="flex items-center gap-1.5 text-xs font-medium">
                <span className="flex size-4 items-center justify-center rounded-full bg-primary/10 text-[10px] font-bold">
                  3
                </span>
                <span>Venue & Review</span>
              </div>
            </button>
          </div>
        </div>

        {activationBanner}

        {error && (
          <Alert variant="destructive">
            <AlertCircle className="size-4" />
            <AlertDescription className="text-xs">{error}</AlertDescription>
          </Alert>
        )}

        <Form {...form}>
          <form onSubmit={form.handleSubmit(submit)} className="space-y-6">
            {/* ── STEP 1: Account & Organization ── */}
            {currentStep === "account" && (
              <div className="space-y-4">
                <FormField
                  control={form.control}
                  name="org_name"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1.5">
                        <Building2 className="size-3.5 text-muted-foreground" />
                        Business / Organization name
                      </FormLabel>
                      <FormControl>
                        <Input
                          placeholder="Ikeja Hotspot Ltd"
                          className="h-10"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <div className="grid gap-4 sm:grid-cols-2">
                  <FormField
                    control={form.control}
                    name="owner_name"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className="flex items-center gap-1.5">
                          <User className="size-3.5 text-muted-foreground" />
                          Administrator name
                        </FormLabel>
                        <FormControl>
                          <Input
                            placeholder="Ada Okonkwo"
                            className="h-10"
                            {...field}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <FormField
                    control={form.control}
                    name="phone"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className="flex items-center gap-1.5">
                          <Phone className="size-3.5 text-muted-foreground" />
                          Phone number
                        </FormLabel>
                        <FormControl>
                          <Input
                            placeholder="+2348012345678"
                            className="h-10"
                            {...field}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>

                <FormField
                  control={form.control}
                  name="email"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1.5">
                        <Mail className="size-3.5 text-muted-foreground" />
                        Work email (operator login)
                      </FormLabel>
                      <FormControl>
                        <Input
                          type="email"
                          autoComplete="email"
                          placeholder="ada@ikejahotspot.com"
                          className="h-10"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name="password"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className="flex items-center gap-1.5">
                        <Lock className="size-3.5 text-muted-foreground" />
                        Password (minimum 10 characters)
                      </FormLabel>
                      <FormControl>
                        <PasswordInput
                          autoComplete="new-password"
                          className="h-10"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <div className="pt-2">
                  <Button
                    type="button"
                    onClick={handleNextFromAccount}
                    className="h-11 w-full gap-2 text-sm font-semibold"
                  >
                    <span>Continue to Plan Selection</span>
                    <ArrowRight className="size-4" />
                  </Button>
                </div>
              </div>
            )}

            {/* ── STEP 2: Plan Selection ── */}
            {currentStep === "plan" && (
              <div className="space-y-5">
                <div className="flex items-center justify-between rounded-lg border border-primary/20 bg-primary/5 px-4 py-3 text-xs">
                  <div className="flex items-center gap-2 text-foreground">
                    <Sparkles className="size-4 text-primary shrink-0" />
                    <span className="font-medium">
                      All plans start with an unrestricted 14-day free trial.
                    </span>
                  </div>
                  <span className="rounded bg-primary/10 px-2 py-0.5 font-semibold text-primary">
                    No card required
                  </span>
                </div>

                {loadingPlans ? (
                  <div className="flex justify-center py-10">
                    <Loader2 className="size-6 animate-spin text-muted-foreground" />
                  </div>
                ) : (
                  <div className="grid gap-3.5 sm:grid-cols-2">
                    {plans.map((p) => {
                      const isSelected = selectedPlanCode === p.code;
                      const isPopular = p.code === "growth-monthly";
                      return (
                        <div
                          key={p.code}
                          onClick={() => form.setValue("plan_code", p.code)}
                          className={cn(
                            "relative flex cursor-pointer flex-col justify-between rounded-xl border p-4.5 text-left transition-all",
                            isSelected
                              ? "border-primary bg-primary/[0.03] ring-2 ring-primary/20 shadow-sm"
                              : "border-border/70 hover:border-border hover:bg-muted/30",
                          )}
                        >
                          {isPopular && (
                            <span className="absolute -top-2.5 right-4 rounded-full bg-primary px-2.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-primary-foreground shadow-xs">
                              Recommended
                            </span>
                          )}

                          <div className="space-y-3">
                            <div className="flex items-start justify-between">
                              <div>
                                <h3 className="font-semibold text-foreground text-base">
                                  {p.name}
                                </h3>
                                <p className="text-xs text-muted-foreground">
                                  {p.max_sites === 1 ? "1 site" : `Up to ${p.max_sites} sites`} ·{" "}
                                  {p.max_routers} routers max
                                </p>
                              </div>
                              <div
                                className={cn(
                                  "flex size-5 shrink-0 items-center justify-center rounded-full border transition-colors",
                                  isSelected
                                    ? "border-primary bg-primary text-primary-foreground"
                                    : "border-muted-foreground/30 bg-background",
                                )}
                              >
                                {isSelected && <Check className="size-3" />}
                              </div>
                            </div>

                            <div className="space-y-1">
                              <div className="flex items-baseline gap-1">
                                <span className="text-2xl font-bold tracking-tight text-foreground">
                                  {formatNaira(p.amount_kobo)}
                                </span>
                                <span className="text-xs text-muted-foreground">/ month</span>
                              </div>
                              <p className="text-[11px] font-medium text-emerald-600 dark:text-emerald-400">
                                14 days free trial included
                              </p>
                            </div>

                            <div className="border-t border-border/50 pt-2.5">
                              <ul className="space-y-1.5 text-xs text-muted-foreground">
                                {p.features.slice(0, 3).map((feat, i) => (
                                  <li key={i} className="flex items-center gap-2">
                                    <Check className="size-3 text-primary shrink-0" />
                                    <span>{feat}</span>
                                  </li>
                                ))}
                              </ul>
                            </div>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}

                <div className="flex items-center justify-between gap-3 pt-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setCurrentStep("account")}
                    className="gap-1.5 text-sm"
                  >
                    <ArrowLeft className="size-4" />
                    <span>Back</span>
                  </Button>
                  <Button
                    type="button"
                    onClick={handleNextFromPlan}
                    className="gap-1.5 text-sm font-semibold"
                  >
                    <span>Continue to Venue Setup</span>
                    <ArrowRight className="size-4" />
                  </Button>
                </div>
              </div>
            )}

            {/* ── STEP 3: Venue Setup & Summary ── */}
            {currentStep === "venue" && (
              <div className="space-y-5">
                <div className="space-y-4">
                  <FormField
                    control={form.control}
                    name="first_site_name"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className="flex items-center gap-1.5">
                          <MapPin className="size-3.5 text-muted-foreground" />
                          First site / venue name
                        </FormLabel>
                        <FormControl>
                          <Input
                            placeholder="e.g. Main Campus, Ikeja HQ, Airport Lounge"
                            className="h-10"
                            {...field}
                          />
                        </FormControl>
                        <FormDescription className="text-xs">
                          You can connect routers to this site immediately after signup.
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />

                  <div className="grid gap-4 sm:grid-cols-2">
                    <FormField
                      control={form.control}
                      name="country"
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel className="flex items-center gap-1.5">
                            <Globe2 className="size-3.5 text-muted-foreground" />
                            Country
                          </FormLabel>
                          <FormControl>
                            <select
                              className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                              value={field.value}
                              onChange={(e) => {
                                field.onChange(e.target.value);
                                form.setValue(
                                  "currency",
                                  e.target.value === "UG" ? "UGX" : "NGN",
                                );
                              }}
                            >
                              <option value="NG">Nigeria (NGN)</option>
                              <option value="UG">Uganda (UGX)</option>
                              <option value="KE">Kenya (KES)</option>
                              <option value="GH">Ghana (GHS)</option>
                            </select>
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />

                    <FormField
                      control={form.control}
                      name="currency"
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>Settlement Currency</FormLabel>
                          <FormControl>
                            <Input readOnly className="h-10 bg-muted/30" {...field} />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  </div>
                </div>

                {/* Plan and Workspace Summary Review Card */}
                <div className="rounded-xl border border-border/80 bg-muted/30 p-4 space-y-3">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                      Onboarding Summary
                    </span>
                    <button
                      type="button"
                      onClick={() => setCurrentStep("plan")}
                      className="text-xs font-medium text-primary hover:underline"
                    >
                      Change Plan
                    </button>
                  </div>

                  <div className="grid grid-cols-2 gap-2 text-xs">
                    <div>
                      <span className="text-muted-foreground">Organization:</span>
                      <p className="font-semibold text-foreground">
                        {form.watch("org_name") || "—"}
                      </p>
                    </div>
                    <div>
                      <span className="text-muted-foreground">Administrator:</span>
                      <p className="font-semibold text-foreground">
                        {form.watch("owner_name") || "—"}
                      </p>
                    </div>
                    <div>
                      <span className="text-muted-foreground">Selected Plan:</span>
                      <p className="font-semibold text-foreground">
                        {selectedPlan.name} ({formatNaira(selectedPlan.amount_kobo)}/mo)
                      </p>
                    </div>
                    <div>
                      <span className="text-muted-foreground">Hardware Quota:</span>
                      <p className="font-semibold text-foreground">
                        {selectedPlan.max_sites} Sites · {selectedPlan.max_routers} Routers
                      </p>
                    </div>
                  </div>

                  <div className="flex items-center gap-2 border-t border-border/50 pt-2.5 text-xs text-emerald-600 dark:text-emerald-400 font-medium">
                    <ShieldCheck className="size-4 shrink-0" />
                    <span>
                      14-day full free trial activated on launch. Zero charge today.
                    </span>
                  </div>
                </div>

                <div className="flex items-center justify-between gap-3 pt-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setCurrentStep("plan")}
                    className="gap-1.5 text-sm"
                  >
                    <ArrowLeft className="size-4" />
                    <span>Back</span>
                  </Button>
                  <Button
                    type="submit"
                    className="gap-2 h-11 px-6 text-sm font-semibold"
                    disabled={form.formState.isSubmitting}
                  >
                    {form.formState.isSubmitting ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Rocket className="size-4" />
                    )}
                    <span>Launch Workspace (14 Days Free)</span>
                  </Button>
                </div>
              </div>
            )}

            <p className="text-center text-xs text-muted-foreground pt-1">
              Already have an organization?{" "}
              <Link
                href="/login"
                className="text-primary underline-offset-4 hover:underline font-medium"
              >
                Sign in
              </Link>
            </p>
          </form>
        </Form>
      </div>
    </AuthShell>
  );
}

function ActivationCodeStep({
  onValidated,
  registrationEnabled,
}: {
  onValidated: (code: string, note: string) => void;
  registrationEnabled: boolean;
}) {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handlePaste() {
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        setCode(text.toUpperCase());
        toast.success("Code pasted from clipboard");
      }
    } catch {
      toast.error("Clipboard access was not permitted");
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    const parsed = activationCodeSchema.safeParse(code);
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Enter your activation code");
      return;
    }
    setBusy(true);
    try {
      const info = await validateActivationCode(parsed.data);
      onValidated(parsed.data, info.note);
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "That activation code is not valid, or it has already been used.",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthShell
      title="Workspaces are set up with us"
      description="New Syntropy tenants start with an activation code from our team."
    >
      <form onSubmit={handleSubmit} className="space-y-5">
        {error && (
          <Alert variant="destructive">
            <AlertCircle className="size-4" />
            <AlertDescription className="text-xs">{error}</AlertDescription>
          </Alert>
        )}
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <label
              htmlFor="activation-code"
              className="text-xs font-bold tracking-widest uppercase text-foreground"
            >
              Activation code
            </label>
            <button
              type="button"
              onClick={handlePaste}
              className="inline-flex min-h-9 items-center gap-1 px-1 text-xs font-semibold tracking-wider uppercase text-muted-foreground transition-colors hover:text-foreground"
            >
              <ClipboardPaste className="size-3.5" />
              <span>Paste</span>
            </button>
          </div>
          <Input
            id="activation-code"
            type="text"
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            placeholder="SYA-XXXXX-XXXXX-XXXXX-XXXXX"
            className="h-12 font-mono tracking-widest uppercase"
            value={code}
            disabled={busy}
            onChange={(e) => {
              setCode(e.target.value.toUpperCase());
              setError(null);
            }}
          />
          <p className="text-xs text-muted-foreground">
            We create your organization, first site and operator account once the
            code is accepted. If you already have an account,{" "}
            <Link
              href="/login"
              className="text-primary underline-offset-4 hover:underline"
            >
              sign in
            </Link>{" "}
            — nothing here needs re-doing.
          </p>
        </div>
        <Button type="submit" className="h-12 w-full" disabled={busy}>
          {busy ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <>
              <Ticket className="size-4" />
              <span>Continue</span>
            </>
          )}
        </Button>
        {registrationEnabled ? (
          <p className="text-center text-sm text-muted-foreground">
            No code yet?{" "}
            <Link href="/register" className="text-primary underline underline-offset-4">
              Register your company
            </Link>{" "}
            and our team will set you up.
          </p>
        ) : null}
        <Link
          href="/"
          className={cn(
            buttonVariants({ variant: "secondary" }),
            "w-full justify-center",
          )}
        >
          Back to home
        </Link>
        <p className="text-center text-xs text-muted-foreground">
          By signing in you agree to our Terms and Privacy Policy.
        </p>
      </form>
    </AuthShell>
  );
}
