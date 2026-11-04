import { useEffect, useState } from "react";
import { compOrg, createOrg, extendTrial, listOrgMembers, renameOrg, transferOwner, type CreateOrgResult, type OrgMember } from "../api/lifecycle";
import { listPlans, type PlanRow } from "../api/platform";
import { fieldClass, message, primaryButton, quietButton } from "./ui";

// FR-42: create a tenant, its owner, and its plan. With email off the invite
// link is shown here once.
export function CreateOrgForm({ onCreated }: { onCreated: (orgID: string) => void }) {
  const [plans, setPlans] = useState<PlanRow[]>([]);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [owner, setOwner] = useState("");
  const [plan, setPlan] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<CreateOrgResult | null>(null);

  useEffect(() => {
    listPlans()
      .then((rows) => setPlans(rows.filter((p) => p.active)))
      .catch((err: unknown) => setError(message(err, "Could not load plans.")));
  }, []);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      setResult(await createOrg({ name: name.trim(), owner_email: email.trim(), owner_name: owner.trim(), plan_id: plan }));
    } catch (err) {
      setError(message(err, "Could not create the organization."));
    } finally {
      setBusy(false);
    }
  };

  if (result) {
    return (
      <div className="mt-4 space-y-2 rounded-md border border-border p-4 text-sm">
        <p className="font-medium">Organization created.</p>
        {result.delivery === "email" ? (
          <p>An invite email is queued to the owner. It expires {new Date(result.expires_at).toLocaleString()}.</p>
        ) : (
          <>
            <p>Email is off. Copy this link to the owner now. It works once and is not shown again.</p>
            <input readOnly value={result.invite_url ?? ""} className={fieldClass} onFocus={(e) => e.target.select()} />
          </>
        )}
        <button type="button" className={primaryButton} onClick={() => onCreated(result.org_id)}>
          Open organization
        </button>
      </div>
    );
  }
  return (
    <div className="mt-4 grid gap-3 rounded-md border border-border p-4 text-sm sm:grid-cols-2">
      <label>
        <span className="text-muted-foreground">Organization name</span>
        <input value={name} onChange={(e) => setName(e.target.value)} className={fieldClass} />
      </label>
      <label>
        <span className="text-muted-foreground">Owner email</span>
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} className={fieldClass} />
      </label>
      <label>
        <span className="text-muted-foreground">Owner name (optional)</span>
        <input value={owner} onChange={(e) => setOwner(e.target.value)} className={fieldClass} />
      </label>
      <label>
        <span className="text-muted-foreground">Plan</span>
        <select value={plan} onChange={(e) => setPlan(e.target.value)} className={fieldClass}>
          <option value="">Choose a plan</option>
          {plans.map((p) => (
            <option key={p.id} value={p.id}>
              {p.code} · {p.max_sites} sites · {p.max_routers} routers
            </option>
          ))}
        </select>
      </label>
      {error ? <p role="alert" className="text-destructive sm:col-span-2">{error}</p> : null}
      <div className="sm:col-span-2">
        <button type="button" className={primaryButton} disabled={busy || !name.trim() || !email.trim() || !plan} onClick={() => void submit()}>
          Create organization
        </button>
      </div>
    </div>
  );
}

// FR-43/44: rename and owner transfer.
export function OrgEditPanel({ orgID, orgName, onChanged }: { orgID: string; orgName: string; onChanged: () => void }) {
  const [name, setName] = useState(orgName);
  const [userID, setUserID] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [members, setMembers] = useState<OrgMember[] | null>(null);

  useEffect(() => {
    let cancel = false;
    listOrgMembers(orgID)
      .then((rows) => {
        if (!cancel) setMembers(rows);
      })
      .catch(() => {
        if (!cancel) setMembers([]);
      });
    return () => {
      cancel = true;
    };
  }, [orgID, note]);

  // Only active members who are not already the owner can take ownership.
  const candidates = (members ?? []).filter((m) => m.status === "active" && m.user_status === "active" && m.role !== "owner");

  const run = async (fn: () => Promise<void>, done: string) => {
    setBusy(true);
    setNote(null);
    try {
      await fn();
      setNote(done);
      onChanged();
    } catch (err) {
      setNote(message(err, "The change failed."));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3">
      <h3 className="text-sm font-medium">Edit organization</h3>
      <div className="flex flex-wrap items-end gap-2 text-sm">
        <label className="grow">
          <span className="text-muted-foreground">Name</span>
          <input value={name} onChange={(e) => setName(e.target.value)} className={fieldClass} />
        </label>
        <button type="button" className={quietButton} disabled={busy || name.trim() === orgName} onClick={() => void run(() => renameOrg(orgID, name.trim()), "Renamed.")}>
          Rename
        </button>
      </div>
      <div className="grid gap-2 text-sm sm:grid-cols-2">
        <label>
          <span className="text-muted-foreground">New owner (an active member)</span>
          <select value={userID} onChange={(e) => setUserID(e.target.value)} className={fieldClass} disabled={members === null}>
            <option value="">{members === null ? "Loading members…" : candidates.length ? "Choose a member" : "No eligible members"}</option>
            {candidates.map((m) => (
              <option key={m.user_id} value={m.user_id}>
                {m.display_name ? `${m.display_name} · ` : ""}
                {m.email} ({m.role})
              </option>
            ))}
          </select>
        </label>
        <label>
          <span className="text-muted-foreground">Type {orgName} to confirm</span>
          <input value={confirm} onChange={(e) => setConfirm(e.target.value)} className={fieldClass} autoComplete="off" />
        </label>
        <div>
          <button type="button" className={quietButton} disabled={busy || !userID.trim() || confirm !== orgName} onClick={() => void run(() => transferOwner(orgID, userID.trim(), confirm), "Ownership transferred. The previous owner is now an admin.")}>
            Transfer ownership
          </button>
        </div>
      </div>
      {note ? <p className="text-sm" role="status">{note}</p> : null}
    </div>
  );
}

// FR-45: trial extension and comp. Database only; no payment calls.
export function TrialPanel({ orgID, status, onChanged }: { orgID: string; status: string; onChanged: () => void }) {
  const [days, setDays] = useState("14");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setNote(null);
    try {
      await fn();
      setNote("Saved.");
      onChanged();
    } catch (err) {
      setNote(message(err, "The change failed."));
    } finally {
      setBusy(false);
    }
  };
  const ok = reason.trim().length >= 3;
  return (
    <div className="mt-6 space-y-2 text-sm">
      <h3 className="font-medium">Trial and comp</h3>
      <label className="block">
        <span className="text-muted-foreground">Reason (kept in the audit log)</span>
        <input value={reason} onChange={(e) => setReason(e.target.value)} className={fieldClass} />
      </label>
      <div className="flex flex-wrap items-end gap-2">
        {["trialing", "past_due", "pending"].includes(status) ? (
          <>
            <label>
              <span className="text-muted-foreground">Days</span>
              <input type="number" min={1} max={365} value={days} onChange={(e) => setDays(e.target.value)} className={fieldClass} />
            </label>
            <button type="button" className={quietButton} disabled={busy || !ok} onClick={() => void run(() => extendTrial(orgID, Number(days), reason.trim()))}>
              Extend trial
            </button>
          </>
        ) : null}
        <button type="button" className={quietButton} disabled={busy || !ok} onClick={() => void run(() => compOrg(orgID, reason.trim()))}>
          Comp (active, operator billed)
        </button>
      </div>
      {note ? <p role="status">{note}</p> : null}
    </div>
  );
}
