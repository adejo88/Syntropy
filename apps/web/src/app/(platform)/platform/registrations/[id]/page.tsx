"use client";

import { use, useCallback, useEffect, useState, type FormEvent, type ReactNode } from "react";
import Link from "next/link";
import { ArrowLeft, CheckCircle2, MailCheck, MailWarning } from "lucide-react";
import { PlatformShell } from "@/components/platform/platform-shell";
import { usePlatformRole, usePlatformSession } from "@/components/platform/use-platform-session";
import { PlatformError, PlatformLoading } from "@/components/platform/platform-states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  approveRegistration,
  authFailed,
  formatWhen,
  getRegistration,
  listEmails,
  listPlans,
  message,
  registrationStatusLabel,
  rejectRegistration,
  type ApproveRegistrationResult,
  type PlanRow,
  type RegistrationDetail,
} from "@/lib/platform-api";
import { formatNigerianPhone } from "@/lib/registration";
import { businessTypeLabel, heardFromLabel, routersLabel, sitesLabel, statusVariant } from "@/lib/registration-labels";
import { lockReasonSchema as reasonSchema } from "@/lib/platform-forms";
import { cn } from "@/lib/utils";

export default function PlatformRegistrationDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { token, logout } = usePlatformSession();
  return (
    <PlatformShell title="Application" subtitle="Review a company registration" onLogout={logout}>
      <Detail id={id} token={token ?? ""} onForbidden={() => logout("Session expired or unauthorized")} />
    </PlatformShell>
  );
}

function Detail({ id, token, onForbidden }: { id: string; token: string; onForbidden: () => void }) {
  const { canWrite, role } = usePlatformRole();
  const [reg, setReg] = useState<RegistrationDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [emailOn, setEmailOn] = useState<boolean | null>(null);
  const [approved, setApproved] = useState<ApproveRegistrationResult | null>(null);

  const load = useCallback(async () => {
    try {
      setReg(await getRegistration(id, token));
      setError(null);
    } catch (err) {
      if (authFailed(err)) {
        onForbidden();
        return;
      }
      setError(message(err, "Could not load this application."));
    }
  }, [id, token, onForbidden]);

  useEffect(() => {
    if (!token) return;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- fetch-on-mount, same pattern as other platform pages
    void load();
    // email_enabled rides on the emails list; one tiny read.
    listEmails(token, { limit: 1 })
      .then((p) => setEmailOn(p.email_enabled))
      .catch(() => setEmailOn(null));
  }, [token, load]);

  if (error) return <PlatformError message={error} onRetry={() => void load()} />;
  if (!reg) return <PlatformLoading label="Loading application…" />;

  const open = reg.status === "pending_review" || reg.status === "pending_verification";

  return (
    <div className="grid max-w-4xl gap-4">
      <Link href="/platform/registrations" className="inline-flex items-center gap-1 text-sm text-primary hover:underline">
        <ArrowLeft className="size-4" aria-hidden /> Registrations
      </Link>

      <Card>
        <CardHeader>
          <CardTitle className="flex flex-wrap items-center gap-2">
            {reg.company_name}
            <Badge variant={statusVariant(reg.status)}>{registrationStatusLabel(reg.status)}</Badge>
          </CardTitle>
          <CardDescription>Applied {formatWhen(reg.created_at)}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {reg.email_verified_at ? (
            <p className="flex items-center gap-2 text-sm">
              <MailCheck className="size-4 text-primary" aria-hidden /> Email confirmed {formatWhen(reg.email_verified_at)}
            </p>
          ) : (
            <p className="flex items-center gap-2 text-sm text-amber-700 dark:text-amber-400">
              <MailWarning className="size-4" aria-hidden />
              {reg.status === "pending_verification"
                ? "Waiting for the applicant to confirm their email. It can't be approved until then."
                : "Email not confirmed (email was off when they applied). Check the contact before approving."}
            </p>
          )}
          <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
            <Item label="Contact">{reg.contact_name}</Item>
            <Item label="Email">
              <a className="text-primary hover:underline" href={`mailto:${reg.email}`}>
                {reg.email}
              </a>
            </Item>
            <Item label="Mobile">
              {reg.phone_e164 ? (
                <a className="text-primary hover:underline" href={`tel:${reg.phone_e164}`}>
                  {formatNigerianPhone(reg.phone_e164)}
                </a>
              ) : (
                "—"
              )}
            </Item>
            <Item label="Location">
              {reg.city}, {reg.state}
            </Item>
            <Item label="Business">{businessTypeLabel(reg.business_type)}</Item>
            <Item label="Expected size">
              {sitesLabel(reg.expected_sites)} · {routersLabel(reg.expected_routers)}
            </Item>
            <Item label="Heard about us">{reg.heard_from ? heardFromLabel(reg.heard_from) : "—"}</Item>
            <Item label="Consent">
              {reg.consent_version} · {formatWhen(reg.consented_at)}
              {reg.marketing_opt_in ? " · product news: yes" : " · product news: no"}
            </Item>
          </dl>
          {reg.notes ? (
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Notes from applicant</p>
              <p className="mt-1 whitespace-pre-wrap text-sm">{reg.notes}</p>
            </div>
          ) : null}
          {!open ? (
            <div className="border-t pt-3 text-sm">
              {reg.status === "approved" ? "Approved" : "Rejected"} by {reg.reviewed_by_email ?? "an admin"}{" "}
              {formatWhen(reg.reviewed_at)}
              {reg.reject_reason ? <span className="block text-muted-foreground">Reason: {reg.reject_reason}</span> : null}
              {reg.org_id ? (
                <Link
                  href={`/platform/organizations/${reg.org_id}`}
                  className={cn(buttonVariants({ variant: "outline", size: "sm" }), "mt-2")}
                >
                  Open organization
                </Link>
              ) : null}
            </div>
          ) : null}
        </CardContent>
      </Card>

      {approved ? <ApprovedNotice result={approved} /> : null}

      {open && role !== null && !canWrite ? (
        <Alert>
          <AlertTitle>Read-only</AlertTitle>
          <AlertDescription>Support administrators can view applications but not approve or reject them.</AlertDescription>
        </Alert>
      ) : null}

      {open && canWrite && !approved ? (
        <div className="grid gap-4 md:grid-cols-2">
          {reg.status === "pending_review" ? (
            <ApprovePanel
              reg={reg}
              token={token}
              onForbidden={onForbidden}
              onApproved={(r) => {
                setApproved(r);
                void load();
              }}
            />
          ) : null}
          <RejectPanel reg={reg} token={token} emailOn={emailOn} onForbidden={onForbidden} onDone={() => void load()} />
        </div>
      ) : null}
    </div>
  );
}

function Item({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className="mt-0.5">{children}</dd>
    </div>
  );
}

function ApprovePanel({
  reg,
  token,
  onForbidden,
  onApproved,
}: {
  reg: RegistrationDetail;
  token: string;
  onForbidden: () => void;
  onApproved: (r: ApproveRegistrationResult) => void;
}) {
  const [plans, setPlans] = useState<PlanRow[] | null>(null);
  const [plan, setPlan] = useState("");
  const [name, setName] = useState(reg.company_name);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancel = false;
    listPlans(token)
      .then((rows) => {
        if (cancel) return;
        const active = rows.filter((p) => p.active);
        setPlans(active);
        const operator = active.find((p) => p.code === "operator") ?? (active.length === 1 ? active[0] : undefined);
        if (operator) setPlan(operator.id);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) onForbidden();
        else setError(message(err, "Could not load plans."));
        setPlans([]);
      });
    return () => {
      cancel = true;
    };
  }, [token, onForbidden]);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!plan) {
      setError("Choose a plan.");
      return;
    }
    if (name.trim().length < 2) {
      setError("Enter the organization name.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      onApproved(await approveRegistration(reg.id, { plan_id: plan, company_name: name.trim() }, token));
    } catch (err) {
      if (authFailed(err)) onForbidden();
      else setError(message(err, "Could not approve this application."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Approve</CardTitle>
        <CardDescription>
          Creates the organization and invites {reg.contact_name} as owner to set their password.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form className="space-y-3" onSubmit={submit} noValidate>
          <div className="grid gap-1.5">
            <Label htmlFor="approve-name">Organization name</Label>
            <Input id="approve-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="approve-plan">Plan</Label>
            <select
              id="approve-plan"
              className="flex h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
              value={plan}
              onChange={(e) => setPlan(e.target.value)}
              disabled={!plans}
            >
              <option value="">{plans === null ? "Loading…" : "Choose a plan"}</option>
              {(plans ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.code} · {p.max_sites} sites · {p.max_routers} routers
                </option>
              ))}
            </select>
          </div>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
          <Button type="submit" disabled={busy || !plans?.length}>
            {busy ? "Approving…" : "Approve and invite owner"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}

function RejectPanel({
  reg,
  token,
  emailOn,
  onForbidden,
  onDone,
}: {
  reg: RegistrationDetail;
  token: string;
  emailOn: boolean | null;
  onForbidden: () => void;
  onDone: () => void;
}) {
  const canNotify = Boolean(emailOn) && Boolean(reg.email_verified_at);
  const [reason, setReason] = useState("");
  const [notify, setNotify] = useState(true);
  const [share, setShare] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const parsed = reasonSchema.safeParse(reason);
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? "Give a reason");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await rejectRegistration(reg.id, { reason: parsed.data, notify: notify && canNotify, share_reason: share }, token);
      onDone();
    } catch (err) {
      if (authFailed(err)) onForbidden();
      else setError(message(err, "Could not reject this application."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Reject</CardTitle>
        <CardDescription>The reason is kept for the audit log. It is only sent if you choose to share it.</CardDescription>
      </CardHeader>
      <CardContent>
        <form className="space-y-3" onSubmit={submit} noValidate>
          <div className="grid gap-1.5">
            <Label htmlFor="reject-reason">Reason</Label>
            <textarea
              id="reject-reason"
              rows={3}
              className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              aria-invalid={error ? true : undefined}
            />
          </div>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              className="mt-0.5 size-4"
              checked={notify && canNotify}
              disabled={!canNotify}
              onChange={(e) => setNotify(e.target.checked)}
            />
            <span>
              Email the applicant
              {!canNotify ? (
                <span className="block text-xs text-muted-foreground">
                  {emailOn === false ? "Email is off on this deployment." : "Only confirmed addresses are emailed."}
                </span>
              ) : null}
            </span>
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              className="mt-0.5 size-4"
              checked={share}
              disabled={!notify || !canNotify}
              onChange={(e) => setShare(e.target.checked)}
            />
            Include the reason in the email
          </label>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
          <Button type="submit" variant="destructive" disabled={busy}>
            {busy ? "Rejecting…" : "Reject application"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}

function ApprovedNotice({ result }: { result: ApproveRegistrationResult }) {
  return (
    <Alert>
      <CheckCircle2 className="size-4" />
      <AlertTitle>Approved. Organization created.</AlertTitle>
      <AlertDescription>
        {result.delivery === "email" ? (
          <p>An invite email is queued to the owner. It expires {formatWhen(result.expires_at)}.</p>
        ) : (
          <>
            <p>
              Email is off on this deployment. Send this link to the applicant now. It works once and is not shown
              again.
            </p>
            {result.invite_url ? (
              <Input
                readOnly
                className="mt-3 font-mono text-xs"
                value={result.invite_url}
                aria-label="Owner set-password link"
                onFocus={(e) => e.target.select()}
              />
            ) : null}
          </>
        )}
        <Link
          href={`/platform/organizations/${result.org_id}`}
          className={cn(buttonVariants({ variant: "outline", size: "sm" }), "mt-3")}
        >
          Open organization
        </Link>
      </AlertDescription>
    </Alert>
  );
}
