"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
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

export default function CreateOrganizationPage() {
  const { token, logout } = usePlatformSession();
  const { canWrite, role } = usePlatformRole();
  return (
    <PlatformShell title="Create organization" subtitle="Invite an owner by email and pick their plan" onLogout={logout}>
      {role !== null && !canWrite ? (
        <Alert>
          <AlertTitle>Read-only</AlertTitle>
          <AlertDescription>Support administrators cannot create organizations.</AlertDescription>
        </Alert>
      ) : (
        <CreateOrgForm token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
      )}
    </PlatformShell>
  );
}

function CreateOrgForm({ token, onForbidden }: { token: string; onForbidden: () => void }) {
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
    if (!token) return;
    let cancel = false;
    listPlans(token)
      .then((rows) => {
        if (cancel) return;
        const active = rows.filter((p) => p.active);
        setPlans(active);
        if (active.length === 1) setPlan(active[0]!.id);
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
  }, [token, onForbidden]);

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

  if (result) {
    return (
      <div className="space-y-4">
        <Alert>
          <AlertTitle>Organization created</AlertTitle>
          <AlertDescription>
            {result.delivery === "email" ? (
              <p>An invite email is queued to the owner. It expires {formatWhen(result.expires_at)}.</p>
            ) : (
              <>
                <p>
                  Email is disabled on this deployment (RESEND_API_KEY or SYNTROPY_EMAIL_FROM is not
                  set). Copy this link to the owner now. It works once and is not shown again.
                </p>
                {result.invite_url ? (
                  <Input
                    readOnly
                    className="mt-3 font-mono text-xs"
                    value={result.invite_url}
                    aria-label="Owner invite link"
                    onFocus={(e) => e.target.select()}
                  />
                ) : null}
              </>
            )}
          </AlertDescription>
        </Alert>
        <div className="flex gap-2">
          <Button type="button" onClick={() => router.push(`/platform/organizations/${result.org_id}`)}>
            Open organization
          </Button>
          <Button type="button" variant="outline" onClick={() => router.push("/platform/organizations")}>
            Back to directory
          </Button>
        </div>
      </div>
    );
  }

  return (
    <form className="max-w-xl space-y-4" onSubmit={onSubmit} noValidate>
      <Link href="/platform/organizations" className="inline-flex items-center gap-1 text-sm text-primary hover:underline">
        <ArrowLeft className="size-4" aria-hidden />
        Organizations
      </Link>
      <p className="text-sm text-muted-foreground">
        The owner is invited by email. No activation code is consumed, and public signup stays off.
        Plans show site and router limits, not prices, while billing is unset.
      </p>
      {plans === null ? <PlatformLoading label="Loading plans…" /> : null}
      <div className="grid gap-1.5">
        <Label htmlFor="org-name">Organization name</Label>
        <Input id="org-name" value={name} onChange={(e) => setName(e.target.value)} required autoComplete="organization" />
        {fieldErrors.name ? <p className="text-xs text-destructive">{fieldErrors.name}</p> : null}
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="owner-email">Owner email</Label>
        <Input id="owner-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="email" />
        {fieldErrors.owner_email ? <p className="text-xs text-destructive">{fieldErrors.owner_email}</p> : null}
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="owner-name">Owner name (optional)</Label>
        <Input id="owner-name" value={owner} onChange={(e) => setOwner(e.target.value)} autoComplete="name" />
        {fieldErrors.owner_name ? <p className="text-xs text-destructive">{fieldErrors.owner_name}</p> : null}
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="plan">Plan</Label>
        <select
          id="plan"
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
        {fieldErrors.plan_id ? <p className="text-xs text-destructive">{fieldErrors.plan_id}</p> : null}
      </div>
      {error ? <PlatformError title="Create failed" message={error} /> : null}
      <Button type="submit" disabled={busy || !plans?.length}>
        {busy ? "Creating…" : "Create organization"}
      </Button>
    </form>
  );
}
