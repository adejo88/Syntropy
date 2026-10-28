"use client";

import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Copy, Eye, EyeOff, UserPlus } from "lucide-react";
import { authFetch, type OrgMember } from "@/lib/api";
import {
  inviteMemberSchema,
  type InviteMemberValues,
} from "@/lib/validation/settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { settingsResponse, copySetting } from "./settings-api";
import { useSettingsResource } from "./use-settings-resource";
import { useSettingsEdit } from "./settings-change-guard";

const ROLES = [
  {
    id: "viewer",
    label: "Viewer",
    description:
      "Read-only access to organization views. Cannot change the organization.",
  },
  {
    id: "cashier",
    label: "Cashier",
    description:
      "Read-only access to organization views. Same as a viewer. Cannot change the organization.",
  },
  {
    id: "admin",
    label: "Admin",
    description:
      "Manage organization settings, credentials, and team members. Cannot create another owner.",
  },
] as const;
async function loadMembers(token: string, signal: AbortSignal) {
  const result = await settingsResponse<{ items: OrgMember[] }>(
    await authFetch("/v1/orgs/me/members", token, { signal }),
  );
  return result.items ?? [];
}

export function TeamPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const resource = useSettingsResource(token, loadMembers);
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const [added, setAdded] = useState(false);
  const members = resource.data ?? [];
  const filtered = members.filter((member) =>
    `${member.email} ${member.role}`
      .toLowerCase()
      .includes(query.toLowerCase()),
  );
  return (
    <SettingsSection
      title="Team & access"
      description="See who has access to your organization and add colleagues with the permissions they need."
    >
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="w-full max-w-sm space-y-2">
          <Label htmlFor="member-search">Find a member</Label>
          <Input
            id="member-search"
            type="search"
            placeholder="Search email or role"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        {canWrite && (
          <Button
            disabled={resource.loading || !!resource.error}
            onClick={() => {
              setAdded(false);
              setAdding(true);
            }}
          >
            <UserPlus className="size-4" />
            Add member
          </Button>
        )}
      </div>
      {added && (
        <p role="status" className="text-sm">
          Member added. Organization access is active.
        </p>
      )}
      <SettingsLoadState {...resource} retry={() => void resource.reload()} />
      {!resource.loading && !resource.error && (
        <div className="overflow-hidden rounded-none border">
          <div className="border-b bg-muted/30 px-4 py-3 text-sm font-medium">
            Members · {members.length}
          </div>
          {filtered.length ? (
            <ul className="divide-y">
              {filtered.map((member) => (
                <li
                  key={member.user_id}
                  className="flex flex-wrap items-center justify-between gap-3 p-4"
                >
                  <div className="min-w-0">
                    <p className="break-all text-base font-medium">
                      {member.email}
                    </p>
                    <p className="mt-1 text-sm capitalize text-muted-foreground">
                      {member.status}
                    </p>
                  </div>
                  <span className="rounded-none border px-3 py-1 text-sm capitalize">
                    {member.role}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="p-8 text-sm text-muted-foreground">
              {query
                ? "No members match this search. Try another email or role."
                : "No members to display."}
            </p>
          )}
        </div>
      )}
      <details className="rounded-none border p-4">
        <summary className="cursor-pointer text-sm font-medium">
          About team roles
        </summary>
        <div className="mt-4 space-y-3">
          {ROLES.map((role) => (
            <p key={role.id} className="text-sm">
              <strong>{role.label}</strong>
              <span className="ml-2 text-muted-foreground">
                {role.description}
              </span>
            </p>
          ))}
        </div>
      </details>
      {adding && (
        <AddMemberDialog
          token={token}
          onClose={() => setAdding(false)}
          onAdded={(member) => {
            resource.setData([...members, member]);
            setAdding(false);
            setAdded(true);
          }}
        />
      )}
    </SettingsSection>
  );
}

function AddMemberDialog({
  token,
  onClose,
  onAdded,
}: {
  token: string;
  onClose: () => void;
  onAdded: (member: OrgMember) => void;
}) {
  const form = useForm<InviteMemberValues>({
    resolver: zodResolver(inviteMemberSchema),
    mode: "onBlur",
    defaultValues: { email: "", role: "viewer", password: "" },
  });
  const [visible, setVisible] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { isDirty, isSubmitting, errors } = form.formState;
  const request = useSettingsEdit(isDirty, isSubmitting);
  const password = useWatch({ control: form.control, name: "password" });
  const role = useWatch({ control: form.control, name: "role" });
  const generate = () => {
    const chars =
      "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%";
    let result = "";
    // Rejection sampling avoids modulo bias.
    while (result.length < 18) {
      const bytes = crypto.getRandomValues(new Uint8Array(32));
      for (const byte of bytes) {
        if (byte < 256 - (256 % chars.length) && result.length < 18)
          result += chars[byte % chars.length];
      }
    }
    form.setValue("password", result, {
      shouldDirty: true,
      shouldValidate: true,
    });
  };
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) request(onClose);
      }}
    >
      <DialogContent className="settings-editor max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Add member</DialogTitle>
          <DialogDescription>
            Access starts immediately. No invitation email is sent. Existing
            accounts keep their current password.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={form.handleSubmit(async (values) => {
            setError(null);
            try {
              const member = await settingsResponse<OrgMember>(
                await authFetch("/v1/orgs/me/members", token, {
                  method: "POST",
                  body: JSON.stringify(values),
                }),
              );
              form.reset();
              onAdded(member);
            } catch (err) {
              setError(
                err instanceof Error
                  ? err.message
                  : "Could not add this member.",
              );
            }
          })}
          className="space-y-5"
        >
          <fieldset disabled={isSubmitting} className="space-y-5">
            <div className="space-y-2">
              <Label htmlFor="member-email">Email address</Label>
              <Input
                id="member-email"
                type="email"
                autoComplete="email"
                {...form.register("email")}
                aria-invalid={!!errors.email}
                aria-describedby="member-email-error"
              />
              <p id="member-email-error" className="text-sm text-destructive">
                {errors.email?.message}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="member-role">Role</Label>
              <select
                id="member-role"
                {...form.register("role")}
                className="h-11 w-full rounded-none border bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
              >
                {ROLES.map((role) => (
                  <option key={role.id} value={role.id}>
                    {role.label}
                  </option>
                ))}
              </select>
              <p className="text-sm text-muted-foreground">
                {ROLES.find((item) => item.id === role)?.description}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="member-password">
                Password for a new account
              </Label>
              <div className="flex gap-2">
                <Input
                  id="member-password"
                  type={visible ? "text" : "password"}
                  autoComplete="new-password"
                  {...form.register("password")}
                  aria-invalid={!!errors.password}
                  aria-describedby="member-password-help member-password-error"
                />
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  aria-label={
                    visible
                      ? "Hide new account password"
                      : "Show new account password"
                  }
                  onClick={() => setVisible(!visible)}
                >
                  {visible ? (
                    <EyeOff className="size-4" />
                  ) : (
                    <Eye className="size-4" />
                  )}
                </Button>
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  disabled={!password}
                  aria-label="Copy new account password"
                  onClick={() => void copySetting(password, "Password")}
                >
                  <Copy className="size-4" />
                </Button>
              </div>
              <p
                id="member-password-help"
                className="text-sm text-muted-foreground"
              >
                At least 10 characters for a new user. Leave blank for an
                existing account. Share a new password with your colleague
                through your usual secure channel.
              </p>
              <p
                id="member-password-error"
                className="text-sm text-destructive"
              >
                {errors.password?.message}
              </p>
              <Button type="button" variant="outline" onClick={generate}>
                Generate password
              </Button>
            </div>
          </fieldset>
          <SettingsSaveBar
            label="Add member"
            dirty={isDirty}
            saving={isSubmitting}
            error={error}
            onDiscard={() => {
              form.reset();
              setError(null);
            }}
          />
        </form>
      </DialogContent>
    </Dialog>
  );
}
