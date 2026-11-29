"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { CheckCircle2, KeyRound, Loader2 } from "lucide-react";
import { completePlatformSetup } from "@/lib/platform-api";
import {
  adminSetupSchema,
  type AdminSetupValues,
} from "@/lib/validation/onboarding";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button } from "@/components/ui/button";
import { PasswordInput } from "@/components/ui/password-input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

export default function SetupAdminPage() {
  return (
    <Suspense
      fallback={
        <AuthShell
          title="Platform admin setup"
          description="Loading…"
        >
          <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" />
        </AuthShell>
      }
    >
      <SetupAdminInner />
    </Suspense>
  );
}

function SetupAdminInner() {
  const router = useRouter();
  const params = useSearchParams();
  // The token arrives in the fragment-free query (?t=…). It is single-use and
  // short-lived; it is not stored anywhere beyond this submit.
  const token = params.get("t") || "";
  const [error, setError] = useState<string | null>(
    !token
      ? "This setup link is missing its token. Copy the full setup_url from the api startup logs (it opens on the admin host)."
      : null,
  );
  const [done, setDone] = useState(false);

  const form = useForm<AdminSetupValues>({
    resolver: zodResolver(adminSetupSchema),
    defaultValues: { password: "", confirm: "" },
  });

  const submit = async (values: AdminSetupValues) => {
    setError(null);
    try {
      await completePlatformSetup(token, values.password);
      setDone(true);
      window.setTimeout(() => router.push("/platform"), 2500);
    } catch (e) {
      const code = (e as Error & { code?: string }).code;
      setError(
        code === "SETUP_TOKEN_INVALID"
          ? "This setup link is invalid, expired, or already used. Restart the api to print a fresh link, or sign in if you already set a password."
          : e instanceof Error
            ? e.message
            : "Setup failed",
      );
    }
  };

  if (done) {
    return (
      <AuthShell
        title="Platform admin ready"
        description="Your password is set. Sign in to reach the admin console."
      >
        <div className="space-y-5 text-center">
          <CheckCircle2 className="mx-auto size-10 text-primary" aria-hidden />
          <p className="text-sm text-muted-foreground">
            Taking you to sign in…
          </p>
          <Button className="w-full" onClick={() => router.push("/platform")}>
            Sign in now
          </Button>
        </div>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title="Platform admin setup"
      description="Choose the password for the platform admin account. This link works once."
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(submit)} className="space-y-4">
          {error && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{error}</AlertDescription>
            </Alert>
          )}
          <FormField
            control={form.control}
            name="password"
            render={({ field }) => (
              <FormItem>
                <FormLabel>New password (min 10 characters)</FormLabel>
                <FormControl>
                  <PasswordInput
                    autoComplete="new-password"
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  <span className="inline-flex items-center gap-1">
                    <KeyRound className="size-3" aria-hidden />
                    Use a long, unique password — this account administers the
                    whole deployment.
                  </span>
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="confirm"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Confirm password</FormLabel>
                <FormControl>
                  <PasswordInput
                    autoComplete="new-password"
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <Button
            type="submit"
            className="w-full"
            disabled={form.formState.isSubmitting || !token}
          >
            {form.formState.isSubmitting ? (
              <Loader2 className="size-4 animate-spin" />
            ) : null}
            Set password
          </Button>
          <p className="text-center text-xs text-muted-foreground">
            Already set up?{" "}
            <a href="/platform" className="underline-offset-4 hover:underline">
              Sign in
            </a>
          </p>
        </form>
      </Form>
    </AuthShell>
  );
}
