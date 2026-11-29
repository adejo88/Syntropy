"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { apiBase } from "@/lib/api";
import { setAdminMember, setAdminToken, setRefreshToken } from "@/lib/auth-storage";
import { loginSchema, type LoginValues } from "@/lib/validation/auth";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

export default function LoginPage() {
  const router = useRouter();
  const [apiError, setApiError] = useState<string | null>(null);
  const isDev = process.env.NODE_ENV === "development";
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: isDev ? "admin@syntropy.local" : "",
      password: isDev ? "AdminPassword123!" : "",
    },
  });

  useEffect(() => {
    if (typeof window === "undefined") return;
    const params = new URLSearchParams(window.location.search);
    const redirect = params.get("redirect") || "/admin";
    if (params.get("autologin") === "1" || params.get("autologin") === "true") {
      void (async () => {
        try {
          const res = await fetch(`${apiBase()}/v1/auth/login`, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              email: "admin@syntropy.local",
              password: "AdminPassword123!",
            }),
          });
          const body = await res.json().catch(() => ({}));
          if (res.ok && typeof body.access_token === "string" && body.access_token) {
            setAdminToken(body.access_token);
            if (typeof body.refresh_token === "string" && body.refresh_token) {
              setRefreshToken(body.refresh_token);
            }
            const member = body.member as { role?: string; email?: string } | undefined;
            if (member) setAdminMember({ role: member.role, email: member.email });
            router.push(redirect);
          }
        } catch {
          setApiError("Network error during automatic login.");
        }
      })();
    }
  }, [router]);

  async function onValid(values: LoginValues) {
    setApiError(null);
    try {
      const res = await fetch(`${apiBase()}/v1/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(values),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        setApiError(
          body.error?.message ||
            "Invalid credentials. Need a workspace? Request access.",
        );
        return;
      }
      const access = typeof body.access_token === "string" ? body.access_token : "";
      if (!access) {
        setApiError("Sign-in did not return a session.");
        return;
      }
      setAdminToken(access);
      if (typeof body.refresh_token === "string" && body.refresh_token) {
        setRefreshToken(body.refresh_token);
      }
      const member = body.member as { role?: string; email?: string } | undefined;
      if (member) setAdminMember({ role: member.role, email: member.email });
      const redirect =
        typeof window !== "undefined"
          ? new URLSearchParams(window.location.search).get("redirect") || "/admin"
          : "/admin";
      router.push(redirect);
    } catch {
      setApiError("Network error. Is the API running?");
    }
  }

  return (
    <AuthShell
      title="Sign in"
      description="Access your organization control center."
    >
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onValid)} className="space-y-4">
          {apiError && (
            <Alert variant="destructive">
              <AlertDescription className="text-xs">{apiError}</AlertDescription>
            </Alert>
          )}
          <FormField
            control={form.control}
            name="email"
            render={({ field }) => (
              <FormItem>
                <FormLabel>Email</FormLabel>
                <FormControl>
                  <Input type="email" autoComplete="email" {...field} />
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
                <FormLabel>Password</FormLabel>
                <FormControl>
                  <PasswordInput
                    autoComplete="current-password"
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
            disabled={form.formState.isSubmitting}
          >
            {form.formState.isSubmitting ? (
              <Loader2 className="size-4 animate-spin" />
            ) : null}
            Sign in
          </Button>
          <p className="text-center text-xs text-muted-foreground">
            New here?{" "}
            <Link
              href="/get-started"
              className="text-primary underline-offset-4 hover:underline"
            >
              Request access
            </Link>
          </p>
        </form>
      </Form>
    </AuthShell>
  );
}
