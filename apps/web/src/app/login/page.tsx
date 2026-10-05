"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { apiBase } from "@/lib/api";
import { setAdminToken, setRefreshToken } from "@/lib/auth-storage";
import { loginSchema, type LoginValues } from "@/lib/validation/auth";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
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
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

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
      setAdminToken(body.access_token as string);
      if (body.refresh_token) setRefreshToken(body.refresh_token as string);
      router.push("/admin");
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
                  <Input
                    type="password"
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
