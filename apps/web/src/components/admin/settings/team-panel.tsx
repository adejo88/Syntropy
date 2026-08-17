"use client";

import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2, UserPlus, Users } from "lucide-react";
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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";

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
  const form = useForm<InviteMemberValues>({
    resolver: zodResolver(inviteMemberSchema),
    defaultValues: { email: "", role: "admin", password: "" },
  });

  const invite = async (values: InviteMemberValues) => {
    try {
      const res = await authFetch("/v1/orgs/me/members", token, {
        method: "POST",
        body: JSON.stringify({
          email: values.email,
          role: values.role,
          password: values.password,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not invite member");
        return;
      }
      toast.success(`Invited ${values.email} as ${values.role}`);
      form.reset({ email: "", role: "admin", password: "" });
      onChanged();
    } catch {
      toast.error("Network error");
    }
  };

  return (
    <div className="space-y-6 w-full max-w-5xl">
      <div>
        <h3 className="text-lg font-semibold tracking-tight flex items-center gap-2">
          <Users className="size-5 text-primary" />
          Team members
        </h3>
        <p className="text-sm text-muted-foreground mt-1">
          Invite managers, cashiers, or viewers. Owners keep full financial
          control.
        </p>
      </div>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Invite
          </CardTitle>
          <CardDescription>
            New members sign in with the email and temporary password you set.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Form {...form}>
            <form
              onSubmit={form.handleSubmit(invite)}
              className="flex flex-col gap-2 sm:flex-row sm:items-start"
            >
              <FormField
                control={form.control}
                name="email"
                render={({ field }) => (
                  <FormItem className="flex-1">
                    <FormLabel className="sr-only">Email</FormLabel>
                    <FormControl>
                      <Input
                        type="email"
                        placeholder="colleague@example.com"
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="role"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel className="sr-only">Role</FormLabel>
                    <FormControl>
                      <select
                        className="h-10 rounded-md border border-input bg-background px-2 py-2 text-sm"
                        value={field.value}
                        onChange={field.onChange}
                      >
                        <option value="admin">Admin</option>
                        <option value="cashier">Cashier</option>
                        <option value="viewer">Viewer</option>
                      </select>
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
                    <FormLabel className="sr-only">Temporary password</FormLabel>
                    <FormControl>
                      <Input
                        type="password"
                        autoComplete="new-password"
                        placeholder="Temp password (10+)"
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <Button type="submit" disabled={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <UserPlus className="size-4" />
                )}
                Invite
              </Button>
            </form>
          </Form>
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader>
          <CardTitle className="normal-case text-base tracking-tight">
            Members ({members.length})
          </CardTitle>
        </CardHeader>
        <CardContent>
          {loading && members.length === 0 ? (
            <Skeleton className="h-24 w-full" />
          ) : members.length === 0 ? (
            <p className="text-sm text-muted-foreground py-4 text-center">
              No members listed yet.
            </p>
          ) : (
            <ul className="space-y-2">
              {members.map((m) => (
                <li
                  key={m.user_id}
                  className="flex items-center justify-between border border-border/70 p-3 bg-card/40"
                >
                  <div>
                    <p className="text-sm font-medium">{m.email}</p>
                    <p className="text-[10px] text-muted-foreground capitalize">
                      {m.status}
                    </p>
                  </div>
                  <Badge variant="outline" className="uppercase text-[10px]">
                    {m.role}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
