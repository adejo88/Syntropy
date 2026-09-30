"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  Check,
  Copy,
  Dice5,
  KeyRound,
  Loader2,
  Lock,
  Mail,
  Search,
  Shield,
  ShieldAlert,
  ShieldCheck,
  UserCheck,
  UserPlus,
  Users,
} from "lucide-react";
import { toast } from "sonner";
import { authFetch, type OrgMember } from "@/lib/api";
import {
  inviteMemberSchema,
  type InviteMemberValues,
} from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";
import { cn } from "@/lib/utils";

const ROLE_DESCRIPTIONS = [
  {
    role: "admin",
    name: "Admin / Manager",
    badgeColor: "border-primary/40 bg-primary/10 text-primary",
    description: "Full control over routers, sites, packages, payments, and team members.",
  },
  {
    role: "cashier",
    name: "Cashier / Field Agent",
    badgeColor: "border-emerald-500/40 bg-emerald-500/10 text-emerald-500",
    description: "Voucher generation, over-the-counter cash payments, and customer search.",
  },
  {
    role: "viewer",
    name: "Viewer / Auditor",
    badgeColor: "border-muted text-muted-foreground",
    description: "Read-only access to network telemetry, session graphs, and audit trails.",
  },
];

function generateSecurePassword(): string {
  const chars = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%";
  let pass = "";
  for (let i = 0; i < 14; i++) {
    pass += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return pass;
}

export function TeamPanel({
  token,
  members,
  loading,
  onChanged,
}: {
  token: string;
  members: OrgMember[];
  loading: boolean;
  onChanged: () => void;
}) {
  const [copiedPass, setCopiedPass] = useState(false);
  const [searchFilter, setSearchFilter] = useState("");

  const form = useForm<InviteMemberValues>({
    resolver: zodResolver(inviteMemberSchema),
    defaultValues: { email: "", role: "admin", password: "" },
  });

  const handleGeneratePassword = () => {
    const pw = generateSecurePassword();
    form.setValue("password", pw, { shouldValidate: true });
    toast.success("Generated random secure password");
  };

  const copyPasswordToClipboard = async () => {
    const pw = form.getValues("password");
    if (!pw) return;
    await navigator.clipboard.writeText(pw);
    setCopiedPass(true);
    toast.success("Password copied to clipboard");
    setTimeout(() => setCopiedPass(false), 2000);
  };

  const invite = async (values: InviteMemberValues) => {
    try {
      const res = await authFetch("/v1/orgs/me/members", token, {
        method: "POST",
        body: JSON.stringify({
          email: values.email.trim().toLowerCase(),
          role: values.role,
          password: values.password,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not invite team member");
        return;
      }
      toast.success(`Member invited: ${values.email}`);
      form.reset({ email: "", role: "admin", password: "" });
      onChanged();
    } catch {
      toast.error("Network error while creating invitation");
    }
  };

  const filteredMembers = members.filter((m) =>
    m.email.toLowerCase().includes(searchFilter.toLowerCase()) ||
    m.role.toLowerCase().includes(searchFilter.toLowerCase()),
  );

  return (
    <div className="space-y-6 w-full max-w-5xl">
      {/* Header */}
      <div>
        <h3 className="text-lg font-bold tracking-tight flex items-center gap-2">
          <Users className="size-5 text-primary" />
          Team Members & Role-Based Access
        </h3>
        <p className="text-sm text-muted-foreground mt-1 max-w-2xl">
          Invite technicians, front-desk cashiers, or auditors to your workspace. Grant precise privileges with
          enterprise role-based access control (RBAC).
        </p>
      </div>

      {/* Role Matrix Overview */}
      <div className="grid gap-3 sm:grid-cols-3">
        {ROLE_DESCRIPTIONS.map((r) => (
          <div
            key={r.role}
            className="rounded-lg border border-border bg-card/60 p-3.5 space-y-1.5 shadow-2xs"
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold text-foreground">{r.name}</span>
              <Badge variant="outline" className={cn("text-[9px] uppercase font-bold", r.badgeColor)}>
                {r.role}
              </Badge>
            </div>
            <p className="text-[11px] text-muted-foreground leading-relaxed">
              {r.description}
            </p>
          </div>
        ))}
      </div>

      {/* Invite Member Card Form */}
      <Card size="sm" className="border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <UserPlus className="size-4 text-primary" />
            <CardTitle className="text-sm font-bold tracking-tight normal-case">
              Invite New Operator
            </CardTitle>
          </div>
          <CardDescription className="text-xs">
            The user will sign in with their email address and the temporary password specified below.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Form {...form}>
            <form onSubmit={form.handleSubmit(invite)} className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-12">
                {/* Email Field (5 cols) */}
                <div className="sm:col-span-5">
                  <FormField
                    control={form.control}
                    name="email"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className="text-xs font-semibold">Email Address</FormLabel>
                        <FormControl>
                          <Input
                            type="email"
                            placeholder="colleague@operator.net"
                            autoComplete="off"
                            className="text-xs"
                            {...field}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>

                {/* Role Field (3 cols) */}
                <div className="sm:col-span-3">
                  <FormField
                    control={form.control}
                    name="role"
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel className="text-xs font-semibold">Role</FormLabel>
                        <FormControl>
                          <select
                            className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-xs font-medium focus:outline-hidden focus:ring-1 focus:ring-ring"
                            value={field.value}
                            onChange={field.onChange}
                          >
                            <option value="admin">Admin (Full)</option>
                            <option value="cashier">Cashier (Vouchers)</option>
                            <option value="viewer">Viewer (Read-only)</option>
                          </select>
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>

                {/* Password Field (4 cols) */}
                <div className="sm:col-span-4">
                  <FormField
                    control={form.control}
                    name="password"
                    render={({ field }) => (
                      <FormItem>
                        <div className="flex items-center justify-between">
                          <FormLabel className="text-xs font-semibold">Temp Password</FormLabel>
                          <button
                            type="button"
                            onClick={handleGeneratePassword}
                            className="inline-flex items-center gap-1 text-[10px] text-primary hover:underline font-semibold"
                          >
                            <Dice5 className="size-3" />
                            Auto-generate
                          </button>
                        </div>
                        <div className="relative">
                          <FormControl>
                            <Input
                              type="text"
                              autoComplete="new-password"
                              placeholder="Minimum 10 characters"
                              className="font-mono text-xs pr-8"
                              {...field}
                            />
                          </FormControl>
                          {field.value && (
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon-xs"
                              onClick={copyPasswordToClipboard}
                              className="absolute right-1 top-1/2 -translate-y-1/2"
                              title="Copy temporary password"
                            >
                              {copiedPass ? (
                                <Check className="size-3 text-emerald-500" />
                              ) : (
                                <Copy className="size-3" />
                              )}
                            </Button>
                          )}
                        </div>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>
              </div>

              <div className="flex justify-end pt-1">
                <Button type="submit" disabled={form.formState.isSubmitting} size="sm">
                  {form.formState.isSubmitting ? (
                    <Loader2 className="size-4 animate-spin mr-1" />
                  ) : (
                    <UserPlus className="size-4 mr-1" />
                  )}
                  Send Invitation
                </Button>
              </div>
            </form>
          </Form>
        </CardContent>
      </Card>

      {/* Active Members Directory */}
      <Card size="sm" className="border-border">
        <CardHeader className="pb-3">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
            <div>
              <CardTitle className="text-sm font-bold tracking-tight normal-case">
                Directory ({members.length} Member{members.length === 1 ? "" : "s"})
              </CardTitle>
              <CardDescription className="text-xs">
                Active operators and staff with provisioned credentials.
              </CardDescription>
            </div>

            {/* Filter */}
            {members.length > 3 && (
              <div className="relative w-full sm:w-64">
                <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground" />
                <Input
                  placeholder="Filter by email or role…"
                  value={searchFilter}
                  onChange={(e) => setSearchFilter(e.target.value)}
                  className="h-8 pl-8 text-xs"
                />
              </div>
            )}
          </div>
        </CardHeader>
        <CardContent>
          {loading && members.length === 0 ? (
            <div className="space-y-2">
              <Skeleton className="h-12 w-full" />
              <Skeleton className="h-12 w-full" />
            </div>
          ) : filteredMembers.length === 0 ? (
            <div className="py-8 text-center text-xs text-muted-foreground">
              {searchFilter ? "No members match your search criteria." : "No members listed yet."}
            </div>
          ) : (
            <div className="divide-y divide-border border border-border/70 rounded-lg overflow-hidden">
              {filteredMembers.map((m) => {
                const isOwner = m.role === "owner";
                const isAdmin = m.role === "manager" || (m.role as string) === "admin";
                const isCashier = m.role === "cashier";

                // First letter avatar
                const initials = (m.email[0] || "U").toUpperCase();

                return (
                  <div
                    key={m.user_id}
                    className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-3.5 bg-card/40 hover:bg-muted/20 transition-colors"
                  >
                    <div className="flex items-center gap-3">
                      <div
                        className={cn(
                          "flex size-8 shrink-0 items-center justify-center rounded-full font-mono text-xs font-bold",
                          isOwner
                            ? "bg-purple-500/20 text-purple-400 border border-purple-500/30"
                            : isAdmin
                              ? "bg-primary/20 text-primary border border-primary/30"
                              : isCashier
                                ? "bg-emerald-500/20 text-emerald-400 border border-emerald-500/30"
                                : "bg-muted text-muted-foreground border border-border",
                        )}
                      >
                        {initials}
                      </div>

                      <div>
                        <p className="text-xs font-semibold text-foreground font-mono">
                          {m.email}
                        </p>
                        <p className="text-[10px] text-muted-foreground flex items-center gap-1.5 mt-0.5">
                          <span
                            className={cn(
                              "size-1.5 rounded-full shrink-0",
                              m.status === "active"
                                ? "bg-emerald-500"
                                : m.status === "invited"
                                  ? "bg-amber-500"
                                  : "bg-muted-foreground",
                            )}
                          />
                          <span className="capitalize">{m.status}</span>
                        </p>
                      </div>
                    </div>

                    <div className="flex items-center gap-2 self-end sm:self-auto">
                      <Badge
                        variant="outline"
                        className={cn(
                          "font-mono text-[9px] font-bold uppercase",
                          isOwner
                            ? "border-purple-500/40 bg-purple-500/10 text-purple-400"
                            : isAdmin
                              ? "border-primary/40 bg-primary/10 text-primary"
                              : isCashier
                                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                                : "border-muted text-muted-foreground",
                        )}
                      >
                        {m.role}
                      </Badge>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
