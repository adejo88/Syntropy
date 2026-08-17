"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { apiBase } from "@/lib/api";
import {
  getStartedSchema,
  type GetStartedValues,
} from "@/lib/validation/onboarding";
import { AuthShell } from "@/components/auth/auth-shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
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

export default function GetStartedPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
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

  const submit = async (values: GetStartedValues) => {
    setError(null);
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

  return (
    <AuthShell
      title="Create your organization"
      description="Set up your Syntropy control center. No seed data — this is your real tenant."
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
    </AuthShell>
  );
}
