"use client";

import { useMemo, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Copy, UserPlus } from "lucide-react";
import { toast } from "sonner";
import {
  authFetch,
  type InviteResult,
  type MemberList,
  type OrgMember,
  type OrgProfile,
} from "@/lib/api";
import {
  inviteMemberSchema,
  transferOwnershipSchema,
  type InviteMemberValues,
} from "@/lib/validation/settings";
import { getTokenClaims } from "@/components/admin/use-admin-session";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  SettingsSection,
  SettingsLoadState,
  SettingsSaveBar,
} from "./settings-section";
import { settingsResponse, copySetting, loadOrganization } from "./settings-api";
import { useSettingsResource } from "./use-settings-resource";

const ROLES = [
  {
    id: "owner",
    label: "Owner",
    description:
      "Full access, including billing and transferring ownership. An organization must keep at least one owner.",
  },
  {
    id: "admin",
    label: "Admin",
    description:
      "Manage settings, payment credentials, and the team (except owners). Cannot transfer ownership or change the Syntropy plan.",
  },
  {
    id: "cashier",
    label: "Cashier",
    description:
      "Can sign in and view the organization. The API treats this role as read-only, the same as a viewer.",
  },
  {
    id: "viewer",
    label: "Viewer",
    description: "Read-only access. Cannot change the organization or the team.",
  },
] as const;

const ASSIGNABLE = ROLES.filter((r) => r.id !== "owner");

const PERMISSIONS: { action: string; owner: boolean; admin: boolean; cashier: boolean; viewer: boolean }[] = [
  { action: "View dashboard, sites, sessions, and reports", owner: true, admin: true, cashier: true, viewer: true },
  { action: "Create and change packages, vouchers, and routers", owner: true, admin: true, cashier: false, viewer: false },
  { action: "Organization settings and payment credentials", owner: true, admin: true, cashier: false, viewer: false },
  { action: "Invite, change, and remove team members", owner: true, admin: true, cashier: false, viewer: false },
  { action: "Change an owner's role or transfer ownership", owner: true, admin: false, cashier: false, viewer: false },
  { action: "See the Syntropy plan and usage", owner: true, admin: true, cashier: true, viewer: true },
];

function loadMembers(
  page: number,
  q: string,
  role: string,
  status: string,
) {
  return async (token: string, signal: AbortSignal): Promise<MemberList> => {
    const params = new URLSearchParams();
    params.set("page", String(page));
    params.set("limit", "20");
    if (q) params.set("q", q);
    if (role) params.set("role", role);
    if (status) params.set("status", status);
    return settingsResponse<MemberList>(
      await authFetch(`/v1/orgs/me/members?${params}`, token, { signal }),
    );
  };
}

function formatWhen(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString([], { day: "numeric", month: "short", year: "numeric" });
}

export function TeamPanel({
  token,
  canWrite,
}: {
  token: string;
  canWrite: boolean;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const claims = getTokenClaims(token);
  const selfId = claims?.sub;
  const isOwner = claims?.role === "owner";

  const q = params.get("q") ?? "";
  const role = params.get("role") ?? "";
  const status = params.get("status") ?? "";
  const page = Math.max(1, Number(params.get("page") || "1") || 1);

  const loader = useMemo(
    () => loadMembers(page, q, role, status),
    [page, q, role, status],
  );
  const resource = useSettingsResource(token, loader);
  const org = useSettingsResource(token, loadOrganization);
  const [inviting, setInviting] = useState(false);
  const [inviteLink, setInviteLink] = useState<InviteResult | null>(null);
  const [removing, setRemoving] = useState<OrgMember | null>(null);
  const [transfer, setTransfer] = useState<OrgMember | null>(null);

  const setFilters = (patch: Record<string, string>) => {
    const next = new URLSearchParams(params.toString());
    next.set("tab", "team");
    for (const [key, value] of Object.entries(patch)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    if (!("page" in patch)) next.delete("page");
    router.replace(`${pathname}?${next}`, { scroll: false });
  };

  const list = resource.data;
  const members = list?.items ?? [];
  const owners = members.filter((m) => m.role === "owner" && m.status === "active");
  // Last-owner protection also needs the full set; use a count from unfiltered data when possible.
  // The API enforces this; the UI hides actions when this page already shows a single owner.
  const lastOwnerId =
    !q && !role && !status && owners.length === 1 ? owners[0]?.user_id : undefined;

  return (
    <SettingsSection
      title="Team & access"
      description="See who can sign in to this company, invite colleagues, and manage their roles. Invitees set their own password through a one-time link."
    >
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="grid w-full max-w-2xl gap-3 sm:grid-cols-3">
          <div className="space-y-2">
            <Label htmlFor="member-search">Find a member</Label>
            <Input
              id="member-search"
              type="search"
              placeholder="Search email or name"
              defaultValue={q}
              key={`q-${q}`}
              onChange={(event) => {
                const value = event.target.value;
                window.clearTimeout((event.target as HTMLInputElement & { t?: number }).t);
                const el = event.target as HTMLInputElement & { t?: number };
                el.t = window.setTimeout(() => setFilters({ q: value }), 300);
              }}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="member-role-filter">Role</Label>
            <select
              id="member-role-filter"
              value={role}
              onChange={(e) => setFilters({ role: e.target.value })}
              className="h-11 w-full rounded-none border bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
            >
              <option value="">All roles</option>
              {ROLES.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.label}
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="member-status-filter">Status</Label>
            <select
              id="member-status-filter"
              value={status}
              onChange={(e) => setFilters({ status: e.target.value })}
              className="h-11 w-full rounded-none border bg-background px-3 text-base focus-visible:outline-2 focus-visible:outline-ring"
            >
              <option value="">All statuses</option>
              <option value="active">Active</option>
              <option value="invited">Pending invite</option>
              <option value="disabled">Disabled</option>
            </select>
          </div>
        </div>
        {canWrite && (
          <Button
            disabled={resource.loading || !!resource.error}
            onClick={() => setInviting(true)}
          >
            <UserPlus className="size-4" />
            Invite member
          </Button>
        )}
      </div>

      <SettingsLoadState {...resource} retry={() => void resource.reload()} />

      {!resource.loading && !resource.error && list && (
        <>
          <div className="overflow-hidden rounded-none border">
            <div className="border-b bg-muted/30 px-4 py-3 text-sm font-medium">
              Members · {list.total}
            </div>
            {members.length ? (
              <ul className="divide-y">
                {members.map((member) => (
                  <MemberRow
                    key={member.id}
                    member={member}
                    canWrite={canWrite}
                    isOwner={isOwner}
                    selfId={selfId}
                    lastOwner={lastOwnerId === member.user_id}
                    token={token}
                    onChanged={() => void resource.reload()}
                    onRemove={() => setRemoving(member)}
                    onTransfer={() => setTransfer(member)}
                    onInviteLink={setInviteLink}
                  />
                ))}
              </ul>
            ) : (
              <p className="p-8 text-sm text-muted-foreground">
                {q || role || status
                  ? "No members match these filters."
                  : "No members to display."}
              </p>
            )}
          </div>
          <Pager
            page={list.page}
            limit={list.limit}
            total={list.total}
            onPage={(next) => setFilters({ page: next > 1 ? String(next) : "" })}
          />
        </>
      )}

      <details className="rounded-none border p-4">
        <summary className="cursor-pointer text-sm font-medium">
          Roles and permissions
        </summary>
        <div className="mt-4 space-y-3">
          {ROLES.map((r) => (
            <p key={r.id} className="text-sm">
              <strong>{r.label}</strong>
              <span className="ml-2 text-muted-foreground">{r.description}</span>
            </p>
          ))}
        </div>
        <div className="mt-5 overflow-x-auto">
          <table className="w-full text-sm">
            <caption className="sr-only">Permissions by role</caption>
            <thead className="border-b text-left text-muted-foreground">
              <tr>
                <th className="py-2 pr-3 font-medium">Action</th>
                <th className="px-3 py-2 font-medium">Owner</th>
                <th className="px-3 py-2 font-medium">Admin</th>
                <th className="px-3 py-2 font-medium">Cashier</th>
                <th className="px-3 py-2 font-medium">Viewer</th>
              </tr>
            </thead>
            <tbody>
              {PERMISSIONS.map((row) => (
                <tr key={row.action} className="border-b last:border-0">
                  <th scope="row" className="py-2 pr-3 text-left font-normal">
                    {row.action}
                  </th>
                  {(["owner", "admin", "cashier", "viewer"] as const).map((id) => (
                    <td key={id} className="px-3 py-2">
                      {row[id] ? "Yes" : "—"}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>

      {inviting && (
        <InviteDialog
          token={token}
          onClose={() => setInviting(false)}
          onInvited={(result) => {
            setInviting(false);
            void resource.reload();
            if (result.delivery === "console_link" && result.invite_url) {
              setInviteLink(result);
            } else if (result.delivery === "existing_account") {
              toast.success(
                `${result.member.email} was added and can sign in with their existing password.`,
              );
            } else {
              toast.success(`Invitation sent to ${result.member.email}.`);
            }
          }}
        />
      )}
      {inviteLink?.invite_url && (
        <InviteLinkDialog
          result={inviteLink}
          onClose={() => setInviteLink(null)}
        />
      )}
      {removing && (
        <RemoveDialog
          token={token}
          member={removing}
          onClose={() => setRemoving(null)}
          onRemoved={() => {
            setRemoving(null);
            toast.success("Member removed");
            void resource.reload();
          }}
        />
      )}
      {transfer && org.data && (
        <TransferDialog
          token={token}
          member={transfer}
          org={org.data}
          onClose={() => setTransfer(null)}
          onDone={() => {
            setTransfer(null);
            toast.success("Ownership transferred");
            void resource.reload();
          }}
        />
      )}
    </SettingsSection>
  );
}

function MemberRow({
  member,
  canWrite,
  isOwner,
  selfId,
  lastOwner,
  token,
  onChanged,
  onRemove,
  onTransfer,
  onInviteLink,
}: {
  member: OrgMember;
  canWrite: boolean;
  isOwner: boolean;
  selfId?: string;
  lastOwner: boolean;
  token: string;
  onChanged: () => void;
  onRemove: () => void;
  onTransfer: () => void;
  onInviteLink: (result: InviteResult) => void;
}) {
  const [busy, setBusy] = useState(false);
  const isSelf = selfId === member.user_id;
  const isOwnerRole = member.role === "owner";
  const pending = member.status === "invited";
  const disabled = member.status === "disabled";

  const act = async (run: () => Promise<void>, ok: string) => {
    setBusy(true);
    try {
      await run();
      toast.success(ok);
      onChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not update this member.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <li className="flex flex-wrap items-start justify-between gap-3 p-4">
      <div className="min-w-0 space-y-1">
        <p className="break-all text-base font-medium">
          {member.display_name || member.email}
          {isSelf ? (
            <span className="ml-2 text-xs font-normal text-muted-foreground">You</span>
          ) : null}
        </p>
        {member.display_name ? (
          <p className="break-all text-sm text-muted-foreground">{member.email}</p>
        ) : null}
        <p className="text-sm text-muted-foreground">
          {pending
            ? `Invite pending · sent ${formatWhen(member.invited_at)}`
            : disabled
              ? "Disabled"
              : `Active · last sign-in ${formatWhen(member.last_login_at)}`}
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {canWrite && !isOwnerRole && !pending ? (
          <select
            aria-label={`Role for ${member.email}`}
            value={member.role}
            disabled={busy}
            onChange={(e) =>
              void act(
                async () => {
                  await settingsResponse(
                    await authFetch(`/v1/orgs/me/members/${member.id}`, token, {
                      method: "PATCH",
                      body: JSON.stringify({ role: e.target.value }),
                    }),
                  );
                },
                "Role updated",
              )
            }
            className="h-11 rounded-none border bg-background px-3 text-sm capitalize focus-visible:outline-2 focus-visible:outline-ring"
          >
            {ASSIGNABLE.map((r) => (
              <option key={r.id} value={r.id}>
                {r.label}
              </option>
            ))}
          </select>
        ) : (
          <span className="rounded-none border px-3 py-1 text-sm capitalize">
            {member.role}
          </span>
        )}
        {canWrite && pending && (
          <>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={() =>
                void act(
                  async () => {
                    const result = await settingsResponse<InviteResult>(
                      await authFetch(
                        `/v1/orgs/me/members/${member.id}/resend`,
                        token,
                        { method: "POST" },
                      ),
                    );
                    if (result.delivery === "console_link" && result.invite_url) {
                      onInviteLink(result);
                    }
                  },
                  "A new invitation link was created",
                )
              }
            >
              Resend
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={onRemove}
            >
              Revoke
            </Button>
          </>
        )}
        {canWrite && !pending && !isOwnerRole && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy || (isSelf && !disabled)}
            onClick={() =>
              void act(
                async () => {
                  await settingsResponse(
                    await authFetch(`/v1/orgs/me/members/${member.id}`, token, {
                      method: "PATCH",
                      body: JSON.stringify({
                        status: disabled ? "active" : "disabled",
                      }),
                    }),
                  );
                },
                disabled ? "Member reactivated" : "Member disabled",
              )
            }
          >
            {disabled ? "Reactivate" : "Disable"}
          </Button>
        )}
        {canWrite && !isOwnerRole && !pending && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={onRemove}
          >
            Remove
          </Button>
        )}
        {isOwner && !isSelf && member.status === "active" && !isOwnerRole && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={onTransfer}
          >
            Make owner
          </Button>
        )}
        {lastOwner && isOwnerRole && (
          <span className="text-xs text-muted-foreground">Last owner</span>
        )}
      </div>
    </li>
  );
}

function InviteDialog({
  token,
  onClose,
  onInvited,
}: {
  token: string;
  onClose: () => void;
  onInvited: (result: InviteResult) => void;
}) {
  const form = useForm<InviteMemberValues>({
    resolver: zodResolver(inviteMemberSchema),
    mode: "onBlur",
    defaultValues: { email: "", role: "viewer" },
  });
  const [error, setError] = useState<string | null>(null);
  const { isDirty, isSubmitting, errors } = form.formState;
  const role = useWatch({ control: form.control, name: "role" });
  return (
    <Dialog open onOpenChange={(open) => !open && !isSubmitting && onClose()}>
      <DialogContent className="settings-editor max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Invite member</DialogTitle>
          <DialogDescription>
            They will set their own password through a one-time link. If email
            is not configured on this server, the link is shown once so you can
            copy it. Existing accounts keep their current password.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={form.handleSubmit(async (values) => {
            setError(null);
            try {
              const result = await settingsResponse<InviteResult>(
                await authFetch("/v1/orgs/me/members", token, {
                  method: "POST",
                  body: JSON.stringify(values),
                }),
              );
              form.reset();
              onInvited(result);
            } catch (err) {
              setError(
                err instanceof Error ? err.message : "Could not send this invitation.",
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
                {ASSIGNABLE.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.label}
                  </option>
                ))}
              </select>
              <p className="text-sm text-muted-foreground">
                {ASSIGNABLE.find((item) => item.id === role)?.description}
              </p>
            </div>
          </fieldset>
          <SettingsSaveBar
            label="Send invitation"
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

function InviteLinkDialog({
  result,
  onClose,
}: {
  result: InviteResult;
  onClose: () => void;
}) {
  const url = result.invite_url ?? "";
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Invitation link</DialogTitle>
          <DialogDescription>
            Email is not sending on this server. Copy this one-time link and
            share it with {result.member.email} through a channel you trust.
            It is shown only this once and expires in 7 days.
          </DialogDescription>
        </DialogHeader>
        <div className="flex gap-2">
          <Input readOnly value={url} aria-label="Invitation link" className="font-mono text-xs" />
          <Button
            type="button"
            size="icon"
            variant="outline"
            aria-label="Copy invitation link"
            onClick={() => void copySetting(url, "Invitation link")}
          >
            <Copy className="size-4" />
          </Button>
        </div>
        <DialogFooter>
          <Button type="button" onClick={onClose}>
            I have copied the link
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function RemoveDialog({
  token,
  member,
  onClose,
  onRemoved,
}: {
  token: string;
  member: OrgMember;
  onClose: () => void;
  onRemoved: () => void;
}) {
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const pending = member.status === "invited";
  const matches = confirm.trim().toLowerCase() === member.email.toLowerCase();
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{pending ? "Revoke invitation" : "Remove member"}</DialogTitle>
          <DialogDescription>
            {pending
              ? `${member.email} will no longer be able to use their invitation link.`
              : `${member.email} will lose access to this organization immediately. Type their email to confirm.`}
          </DialogDescription>
        </DialogHeader>
        {!pending && (
          <div className="space-y-2">
            <Label htmlFor="remove-confirm">Email address</Label>
            <Input
              id="remove-confirm"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="off"
            />
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={busy || (!pending && !matches)}
            onClick={async () => {
              setBusy(true);
              setError(null);
              try {
                await settingsResponse(
                  await authFetch(`/v1/orgs/me/members/${member.id}`, token, {
                    method: "DELETE",
                  }),
                );
                onRemoved();
              } catch (err) {
                setError(err instanceof Error ? err.message : "Could not remove this member.");
                setBusy(false);
              }
            }}
          >
            {busy ? "Removing…" : pending ? "Revoke invitation" : "Remove member"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function TransferDialog({
  token,
  member,
  org,
  onClose,
  onDone,
}: {
  token: string;
  member: OrgMember;
  org: OrgProfile;
  onClose: () => void;
  onDone: () => void;
}) {
  const form = useForm({
    resolver: zodResolver(transferOwnershipSchema),
    defaultValues: { confirm_name: "" },
  });
  const [error, setError] = useState<string | null>(null);
  return (
    <Dialog open onOpenChange={(open) => !open && !form.formState.isSubmitting && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Transfer ownership</DialogTitle>
          <DialogDescription>
            {member.email} will become the owner. You will become an admin.
            This organization will have one owner. Type the organization name
            ({org.name}) to confirm.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={form.handleSubmit(async (values) => {
            setError(null);
            try {
              await settingsResponse(
                await authFetch("/v1/orgs/me/transfer-ownership", token, {
                  method: "POST",
                  body: JSON.stringify({
                    user_id: member.user_id,
                    confirm_name: values.confirm_name,
                  }),
                }),
              );
              onDone();
            } catch (err) {
              setError(err instanceof Error ? err.message : "Could not transfer ownership.");
            }
          })}
          className="space-y-4"
        >
          <div className="space-y-2">
            <Label htmlFor="transfer-name">Organization name</Label>
            <Input
              id="transfer-name"
              autoComplete="off"
              {...form.register("confirm_name")}
            />
          </div>
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" disabled={form.formState.isSubmitting} onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? "Transferring…" : "Transfer ownership"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Pager({
  page,
  limit,
  total,
  onPage,
}: {
  page: number;
  limit: number;
  total: number;
  onPage: (page: number) => void;
}) {
  if (total <= limit && page <= 1) return null;
  const pages = Math.max(1, Math.ceil(total / limit));
  const from = total === 0 ? 0 : (page - 1) * limit + 1;
  const to = Math.min(page * limit, total);
  return (
    <nav
      className="flex flex-wrap items-center justify-between gap-3 text-sm text-muted-foreground"
      aria-label="Member pages"
    >
      <p aria-live="polite">
        {total === 0 ? "No results" : `Showing ${from}–${to} of ${total}`}
      </p>
      <div className="flex gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={page <= 1}
          onClick={() => onPage(page - 1)}
        >
          Previous
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={page >= pages}
          onClick={() => onPage(page + 1)}
        >
          Next
        </Button>
      </div>
    </nav>
  );
}
