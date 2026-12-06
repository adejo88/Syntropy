"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Building2 } from "lucide-react";
import {
  authFailed,
  createOrg,
  formatWhen,
  listPlans,
  message,
  type CreateOrgResult,
  type PlanRow,
} from "@/lib/platform-api";
import { createOrgSchema } from "@/lib/platform-forms";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  token: string;
  onForbidden: () => void;
  /** Called after a successful create so the directory can refresh. */
  onCreated?: (result: CreateOrgResult) => void;
};

export function CreateOrgDialog({
  open,
  onOpenChange,
  token,
  onForbidden,
  onCreated,
}: Props) {
  const router = useRouter();
  const [plans, setPlans] = useState<PlanRow[] | null>(null);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [owner, setOwner] = useState("");
  const [plan, setPlan] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<CreateOrgResult | null>(null);

  useEffect(() => {
    if (!open || !token) return;
    let cancel = false;
    setPlans(null);
    setError(null);
    listPlans(token)
      .then((rows) => {
        if (cancel) return;
        const active = rows.filter((p) => p.active);
        setPlans(active);
        if (active.length === 1) setPlan(active[0]!.id);
        else if (active.some((p) => p.code === "operator")) {
          setPlan(active.find((p) => p.code === "operator")!.id);
        }
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, "Could not load plans."));
        setPlans([]);
      });
    return () => {
      cancel = true;
    };
  }, [open, token, onForbidden]);

  function resetForm() {
    setName("");
    setEmail("");
    setOwner("");
    setPlan("");
    setFieldErrors({});
    setBusy(false);
    setError(null);
    setResult(null);
  }

  function handleOpenChange(next: boolean) {
    if (!next) resetForm();
    onOpenChange(next);
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = createOrgSchema.safeParse({
      name,
      owner_email: email,
      owner_name: owner,
      plan_id: plan,
    });
    if (!parsed.success) {
      const next: Record<string, string> = {};
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) next[key] = issue.message;
      }
      setFieldErrors(next);
      return;
    }
    setFieldErrors({});
    setBusy(true);
    setError(null);
    try {
      const created = await createOrg(
        {
          name: parsed.data.name,
          owner_email: parsed.data.owner_email,
          owner_name: parsed.data.owner_name || undefined,
          plan_id: parsed.data.plan_id,
        },
        token,
      );
      setResult(created);
      onCreated?.(created);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not create the organization."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        {result ? (
          <div className="space-y-4">
            <DialogHeader>
              <DialogTitle>Organization created</DialogTitle>
              <DialogDescription>
                {result.delivery === "email" ? (
                  <>An invite email is queued to the owner. It expires {formatWhen(result.expires_at)}.</>
                ) : (
                  <>
                    Email is disabled on this deployment. Copy this link to the owner now.
                    It works once and is not shown again.
                  </>
                )}
              </DialogDescription>
            </DialogHeader>
            {result.delivery !== "email" && result.invite_url ? (
              <Input
                readOnly
                className="font-mono text-xs"
                value={result.invite_url}
                aria-label="Owner invite link"
                onFocus={(e) => e.target.select()}
              />
            ) : null}
            <DialogFooter className="gap-2 sm:gap-0">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => handleOpenChange(false)}
              >
                Close
              </Button>
              <Button
                type="button"
                size="sm"
                onClick={() => {
                  handleOpenChange(false);
                  router.push(`/platform/organizations/${result.org_id}`);
                }}
              >
                Open organization
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form onSubmit={onSubmit} noValidate>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <Building2 className="size-4 text-primary" />
                <span>Create organization</span>
              </DialogTitle>
              <DialogDescription>
                Invite an owner by email and assign a platform plan. Public signup stays off.
              </DialogDescription>
            </DialogHeader>

            <div className="space-y-4 py-4 text-xs">
              {error ? (
                <Alert variant="destructive">
                  <AlertTitle>Create failed</AlertTitle>
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              ) : null}

              <div className="space-y-1.5">
                <Label htmlFor="create-org-name">Organization name</Label>
                <Input
                  id="create-org-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  autoComplete="organization"
                  placeholder="Acme Wifi"
                />
                {fieldErrors.name ? (
                  <p className="text-xs text-destructive">{fieldErrors.name}</p>
                ) : null}
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="create-org-email">Owner email</Label>
                <Input
                  id="create-org-email"
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required
                  autoComplete="email"
                  placeholder="owner@acme.test"
                />
                {fieldErrors.owner_email ? (
                  <p className="text-xs text-destructive">{fieldErrors.owner_email}</p>
                ) : null}
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="create-org-owner">Owner name (optional)</Label>
                <Input
                  id="create-org-owner"
                  value={owner}
                  onChange={(e) => setOwner(e.target.value)}
                  autoComplete="name"
                />
                {fieldErrors.owner_name ? (
                  <p className="text-xs text-destructive">{fieldErrors.owner_name}</p>
                ) : null}
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="create-org-plan">Plan</Label>
                <select
                  id="create-org-plan"
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
                  value={plan}
                  onChange={(e) => setPlan(e.target.value)}
                  required
                  disabled={!plans}
                >
                  <option value="">{plans === null ? "Loading…" : "Choose a plan"}</option>
                  {(plans ?? []).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.code} · {p.max_sites} sites · {p.max_routers} routers
                      {p.amount_kobo ? "" : " · unbilled"}
                    </option>
                  ))}
                </select>
                {fieldErrors.plan_id ? (
                  <p className="text-xs text-destructive">{fieldErrors.plan_id}</p>
                ) : null}
                {plans && plans.length === 0 ? (
                  <p className="text-xs text-destructive">
                    No active plans. Create a plan first under Plans.
                  </p>
                ) : null}
              </div>
            </div>

            <DialogFooter className="gap-2 sm:gap-0">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => handleOpenChange(false)}
                disabled={busy}
              >
                Cancel
              </Button>
              <Button type="submit" size="sm" disabled={busy || !plans?.length}>
                {busy ? "Creating…" : "Create organization"}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
