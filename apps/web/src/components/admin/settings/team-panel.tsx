"use client";

import { useState } from "react";
import { Loader2, UserPlus, Users } from "lucide-react";
import { toast } from "sonner";
import { authFetch, type OrgMember } from "@/lib/api";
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
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState<
    "manager" | "cashier" | "viewer"
  >("manager");
  const [inviting, setInviting] = useState(false);

  const invite = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!inviteEmail.trim()) return;
    setInviting(true);
    try {
      const res = await authFetch("/v1/orgs/me/members", token, {
        method: "POST",
        body: JSON.stringify({
          email: inviteEmail.trim(),
          role: inviteRole,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        toast.error(body.error?.message || "Could not invite member");
        return;
      }
      toast.success(`Invited ${inviteEmail} as ${inviteRole}`);
      setInviteEmail("");
      onChanged();
    } catch {
      toast.error("Network error");
    } finally {
      setInviting(false);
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
            They sign in with the email you invite (password set by flow or seed).
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={invite} className="flex flex-col sm:flex-row gap-2">
            <div className="flex-1 space-y-1">
              <Label htmlFor="invite-email" className="sr-only">
                Email
              </Label>
              <Input
                id="invite-email"
                type="email"
                placeholder="colleague@example.com"
                value={inviteEmail}
                onChange={(e) => setInviteEmail(e.target.value)}
                required
              />
            </div>
            <select
              className="rounded-md border border-input bg-background px-2 py-2 text-sm h-10"
              value={inviteRole}
              onChange={(e) =>
                setInviteRole(e.target.value as "manager" | "cashier" | "viewer")
              }
            >
              <option value="manager">Manager</option>
              <option value="cashier">Cashier</option>
              <option value="viewer">Viewer</option>
            </select>
            <Button type="submit" disabled={inviting || !inviteEmail.trim()}>
              {inviting ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <UserPlus className="size-4" />
              )}
              Invite
            </Button>
          </form>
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
