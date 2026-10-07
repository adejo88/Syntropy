"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle, ClipboardPaste, Loader2, Ticket } from "lucide-react";
import { toast } from "sonner";
import {
  activateOrganization,
  apiBase,
  fetchSignupState,
  validateActivationCode,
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

export default function GetStartedPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  // null = still asking the API. signup_enabled=false means the onboarding
  // create route is unmounted and self-serve happens through activation codes.
  const [signup, setSignup] = useState<SignupState | null>(null);
  // Validated activation code; non-null switches the closed-signup view from
  // code entry to the org form.
  const [activationCode, setActivationCode] = useState<string | null>(null);
  const [codeNote, setCodeNote] = useState<string>("");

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
    },
  });

  useEffect(() => {
    let active = true;
    void fetchSignupState().then((state) => {
      if (active) setSignup(state);
    });
    return () => {
      active = false;
    };
  }, []);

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
      <div className="flex items-center justify-between gap-3 rounded-md border border-border bg-muted/40 px-3 py-2.5">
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
      title="Create your organization"
      description={
        signup.signup_enabled
          ? "Set up your Syntropy control center. No seed data — this is your real tenant."
          : "Your activation code was accepted. Set up your Syntropy control center — this is your real tenant."
      }
    >
      <div className="space-y-4">
        {activationBanner}
        <Form {...form}>
          <form onSubmit={form.handleSubmit(submit)} className="space-y-4">
            {error && (
              <Alert variant="destructive">
                <AlertDescription className="text-xs">{error}</AlertDescription>
              </Alert>
            )}
            <FormField
              control={form.control}
              name="org_name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Business / organization name</FormLabel>
                  <FormControl>
                    <Input placeholder="Ikeja Hotspot Ltd" {...field} />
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
                    <FormLabel>Your name</FormLabel>
                    <FormControl>
                      <Input placeholder="Ada Okonkwo" {...field} />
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
                    <FormLabel>Phone</FormLabel>
                    <FormControl>
                      <Input placeholder="+234…" {...field} />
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
                  <FormLabel>Email</FormLabel>
                  <FormControl>
                    <Input type="email" autoComplete="email" placeholder="you@business.com" {...field} />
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
                  <FormLabel>Password (min 10 characters)</FormLabel>
                  <FormControl>
                    <Input type="password" autoComplete="new-password" {...field} />
                  </FormControl>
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
                    <FormLabel>Country</FormLabel>
                    <FormControl>
                      <select
                        className="flex h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                        value={field.value}
                        onChange={(e) => {
                          field.onChange(e.target.value);
                          form.setValue(
                            "currency",
                            e.target.value === "UG" ? "UGX" : "NGN",
                          );
                        }}
                      >
                        <option value="NG">Nigeria</option>
                        <option value="UG">Uganda</option>
                        <option value="KE">Kenya</option>
                        <option value="GH">Ghana</option>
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
                    <FormLabel>Currency</FormLabel>
                    <FormControl>
                      <Input readOnly {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <FormField
              control={form.control}
              name="first_site_name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>First site name (optional)</FormLabel>
                  <FormControl>
                    <Input placeholder="Main campus" {...field} />
                  </FormControl>
                  <FormDescription>
                    Leave blank if you will create sites when adding routers. Nothing is auto-seeded.
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <Button
              type="submit"
              className="w-full"
              disabled={form.formState.isSubmitting}
            >
              {form.formState.isSubmitting ? (
                <Loader2 className="size-4 animate-spin" />
              ) : null}
              Create organization
            </Button>
            <p className="text-center text-xs text-muted-foreground">
              Already have an account?{" "}
              <Link href="/login" className="text-primary underline-offset-4 hover:underline">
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
}: {
  onValidated: (code: string, note: string) => void;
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
            <Link href="/login" className="text-primary underline-offset-4 hover:underline">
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
