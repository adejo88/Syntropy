"use client";

import { useCallback, useEffect, useState } from "react";
import { LifeBuoy, Loader2, RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { AdminShell } from "@/components/admin/admin-shell";
import { getTokenClaims, useAdminSession } from "@/components/admin/use-admin-session";
import { authFetch, formatBytes } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

const complaints = [
  "Voucher is not working", "Voucher already used", "Expired before first use",
  "Expired earlier than expected", "Paid but no voucher", "New phone does not work",
  "Phone was reset", "Private or random MAC changed", "Repeated disconnections",
  "Connected to Wi-Fi, no internet", "Portal active, cannot browse", "Idle/offline while browsing",
  "Usage is wrong", "Old active session blocks login", "Maximum devices reached",
  "Redeemed at wrong site", "Redeemed the wrong voucher", "Refund, replacement, data or time credit",
];

type Case = {
  id: string; complaint: string; details: string; status: string; severity: string;
  voucher_id?: string; entitlement_id?: string; payment_intent_id?: string;
  reported_at: string; customer_timezone: string; resolution?: string; created_at: string;
};
type Entitlement = { id: string; status: string; bytes_used: number; bytes_limit?: number; expires_at: string };
type Session = { acct_unique_id: string; entitlement_id: string; start_time?: string; stop_time?: string; update_time?: string; input_octets: number; output_octets: number; online: boolean; terminate_cause?: string };
type Payment = { id: string; status: string; provider: string; provider_reference?: string; amount_kobo: number; currency: string; paid_at?: string; created_at: string };
type Authorization = { entitlement_id: string; reply: string; auth_date: string };
type OutboxJob = { id: string; aggregate_id: string; event_type: string; status: string; attempts: number; failure_class?: string; created_at: string; processed_at?: string; next_attempt_at: string };
type Reservation = { id: string; entitlement_id: string; status: string; device_hint: string; acct_unique_id?: string; last_seen_at: string; expires_at: string; release_reason?: string };
type CaseEvent = { id: string; event_type: string; reason: string; metadata: Record<string, unknown>; created_at: string };
type Recommended = { action: string; label: string; reason: string; owner_only?: boolean; needs_reason?: boolean };
type Approval = { id: string; action_type: string; status: string; reason: string; requested_by?: string; created_at: string };
type Refund = { id: string; amount_kobo: number; currency: string; status: string; reason: string };
type Statement = {
  case_id: string; plan_status: string; bytes_used: number; bytes_limit?: number;
  session_start?: string; session_end?: string; session_end_confirmed?: boolean;
  last_accounting_at?: string; upload_bytes: number; download_bytes: number; total_bytes: number;
  adjustments: number; voucher_hint?: string; redeem_by?: string; access_expires_at?: string;
  redeem_by_enforced?: boolean;
};
type Timeline = {
  case: Case; payments: Payment[]; entitlements: Entitlement[]; authorizations: Authorization[];
  sessions: Session[]; reservations: Reservation[]; outbox: OutboxJob[]; events: CaseEvent[];
  recommended?: Recommended[]; approvals?: Approval[]; refunds?: Refund[];
  voucher?: Record<string, unknown>; statement?: Statement; policy?: Record<string, unknown>;
};

const field = "min-h-10 rounded-md border border-border bg-background px-3 text-sm";

export default function SupportCasesPage() {
  const { token, logout } = useAdminSession();
  const role = token ? getTokenClaims(token)?.role : undefined;
  const [items, setItems] = useState<Case[]>([]);
  const [timeline, setTimeline] = useState<Timeline | null>(null);
  const [complaint, setComplaint] = useState(complaints[0]);
  const [details, setDetails] = useState("");
  const [voucherID, setVoucherID] = useState("");
  const [entitlementID, setEntitlementID] = useState("");
  const [reportedAt, setReportedAt] = useState("");
  const [eventType, setEventType] = useState("case.note");
  const [reason, setReason] = useState("");
  const [resolution, setResolution] = useState("");
  const [nextStatus, setNextStatus] = useState("");
  const [creditKind, setCreditKind] = useState("data_bytes");
  const [creditAmount, setCreditAmount] = useState("");
  const [newMAC, setNewMAC] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const loadCases = useCallback(async () => {
    const res = await authFetch("/v1/support/cases", token);
    if (!res.ok) { setError("Support cases are unavailable."); return; }
    const body = await res.json();
    setItems(body.items ?? []);
  }, [token]);
  const loadTimeline = useCallback(async (id: string) => {
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${id}`, token);
      if (!res.ok) { toast.error("Could not load case evidence"); return; }
      const body = await res.json();
      setTimeline({
        ...body,
        payments: body.payments ?? [],
        authorizations: body.authorizations ?? [],
        reservations: body.reservations ?? [],
        outbox: body.outbox ?? [],
        recommended: body.recommended ?? [],
        approvals: body.approvals ?? [],
        refunds: body.refunds ?? [],
      });
    } finally { setBusy(false); }
  }, [token]);
  useEffect(() => { const t = setTimeout(() => void loadCases(), 0); return () => clearTimeout(t); }, [loadCases]);

  async function createCase(e: React.FormEvent) {
    e.preventDefault(); setBusy(true); setError("");
    try {
      const res = await authFetch("/v1/support/cases", token, { method: "POST", body: JSON.stringify({
        complaint, details, voucher_id: voucherID || null, entitlement_id: entitlementID || null,
        reported_at: reportedAt ? new Date(reportedAt).toISOString() : new Date().toISOString(),
        customer_timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || "Africa/Lagos",
      }) });
      if (!res.ok) { setError("Could not create the case. Check linked UUIDs and permissions."); return; }
      const created = await res.json(); setDetails(""); setVoucherID(""); setEntitlementID("");
      await loadCases(); await loadTimeline(created.id);
    } finally { setBusy(false); }
  }
  async function recordEvent(e: React.FormEvent) {
    e.preventDefault(); if (!timeline) return; setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/events`, token, { method: "POST", body: JSON.stringify({
        event_type: eventType, reason, resolution, status: nextStatus,
      }) });
      if (!res.ok) { toast.error("Could not append the case event"); return; }
      setReason(""); setResolution(""); await loadTimeline(timeline.case.id); await loadCases();
    } finally { setBusy(false); }
  }
  async function retryProvision(id: string) {
    if (!timeline) return; setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/retry-provision`, token, { method: "POST", body: JSON.stringify({
        entitlement_id: id, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Provisioning retry was rejected"); else { toast.success("Provisioning retry queued"); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }
  async function disconnect(session: Session) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/disconnect`, token, { method: "POST", body: JSON.stringify({
        entitlement_id: session.entitlement_id, acct_unique_id: session.acct_unique_id,
        reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Targeted disconnect was rejected"); else { toast.success("Exact-session disconnect queued"); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }
  async function credit(id: string) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    const amount = Number(creditAmount); if (!Number.isSafeInteger(amount) || amount <= 0) { toast.error("Enter a positive whole-number amount"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/credits`, token, { method: "POST", body: JSON.stringify({
        entitlement_id: id, kind: creditKind, amount, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Credit rejected; owner role and a valid case link are required");
      else {
        const body = await res.json() as { status?: string };
        toast.success(body.status === "pending_approval" ? "Credit waiting for a second owner" : "Service credit applied");
        setCreditAmount(""); await loadTimeline(timeline.case.id);
      }
    } finally { setBusy(false); }
  }
  async function retryDelivery(id: string) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/retry-delivery`, token, { method: "POST", body: JSON.stringify({
        entitlement_id: id, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Delivery retry was rejected"); else { toast.success("Reconnect instructions queued for the same payment"); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }
  async function transferDevice(id: string) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    if (!newMAC.trim()) { toast.error("Enter the verified replacement MAC"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/transfer-device`, token, { method: "POST", body: JSON.stringify({
        entitlement_id: id, new_mac: newMAC, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Device transfer was rejected"); else { toast.success("Device transfer queued; credentials were not rotated"); setNewMAC(""); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }
  async function replaceVoucher() {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    const voucherID = timeline.case.voucher_id || (typeof timeline.voucher?.id === "string" ? timeline.voucher.id : "");
    if (!voucherID) { toast.error("Link a voucher to this case first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/replace-voucher`, token, { method: "POST", body: JSON.stringify({
        voucher_id: voucherID, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Replacement was rejected; unused or no-material-use vouchers only");
      else {
        const body = await res.json() as { status?: string; code_hint?: string };
        toast.success(body.status === "pending_approval" ? "Replacement waiting for a second owner" : `Replacement issued ${body.code_hint ?? ""}`.trim());
        await loadTimeline(timeline.case.id);
      }
    } finally { setBusy(false); }
  }
  async function requestRefund(paymentIntentID: string, amountKobo: number) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/refund-request`, token, { method: "POST", body: JSON.stringify({
        payment_intent_id: paymentIntentID, amount_kobo: amountKobo, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Refund request was rejected");
      else {
        const body = await res.json() as { status?: string };
        toast.success(body.status === "pending_approval" ? "Refund request waiting for a second owner" : "Refund request recorded; provider evidence still posts money");
        await loadTimeline(timeline.case.id);
      }
    } finally { setBusy(false); }
  }
  async function approve(id: string) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/approvals`, token, { method: "POST", body: JSON.stringify({
        approval_id: id, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Approval was rejected; a different owner must decide");
      else { toast.success("Pending recovery applied"); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }
  async function releaseReservation(id: string) {
    if (!timeline || !reason.trim()) { toast.error("Enter an audited reason first"); return; }
    setBusy(true);
    try {
      const res = await authFetch(`/v1/support/cases/${timeline.case.id}/release-reservation`, token, { method: "POST", body: JSON.stringify({
        reservation_id: id, reason, idempotency_key: crypto.randomUUID(),
      }) });
      if (!res.ok) toast.error("Reservation is still fresh or does not belong to this case"); else { toast.success("Stale reservation released"); await loadTimeline(timeline.case.id); }
    } finally { setBusy(false); }
  }

  return <AdminShell title="Support Cases" subtitle="Evidence, decisions, and audited customer recovery" onLogout={logout}>
    <div className="grid gap-5 xl:grid-cols-3">
      <Card><CardHeader><CardTitle className="text-base">Open a case</CardTitle><CardDescription>Record the exact customer report before changing access.</CardDescription></CardHeader>
        <CardContent><form onSubmit={createCase} className="space-y-3">
          <select className={field} value={complaint} onChange={(e) => setComplaint(e.target.value)}>{complaints.map((c) => <option key={c}>{c}</option>)}</select>
          <textarea className="min-h-24 w-full rounded-md border border-border bg-background p-3 text-sm" placeholder="Customer report, evidence, and uncertainty" value={details} onChange={(e) => setDetails(e.target.value)} />
          <input className={field} placeholder="Voucher UUID (optional)" value={voucherID} onChange={(e) => setVoucherID(e.target.value)} />
          <input className={field} placeholder="Entitlement UUID (optional)" value={entitlementID} onChange={(e) => setEntitlementID(e.target.value)} />
          <label className="text-xs text-muted-foreground">Reported time<input type="datetime-local" className={field} value={reportedAt} onChange={(e) => setReportedAt(e.target.value)} /></label>
          <Button disabled={busy} type="submit">{busy ? <Loader2 className="animate-spin" /> : <LifeBuoy />}Create case</Button>
          {error && <p className="text-sm text-destructive">{error}</p>}
        </form></CardContent></Card>

      <Card><CardHeader className="flex-row items-center justify-between"><div><CardTitle className="text-base">Cases</CardTitle><CardDescription>Newest updates first.</CardDescription></div><Button variant="outline" size="sm" onClick={() => void loadCases()}><RefreshCw /></Button></CardHeader>
        <CardContent className="max-h-[42rem] space-y-2 overflow-auto">{items.length === 0 && <p className="text-sm text-muted-foreground">No support cases.</p>}{items.map((item) => <button key={item.id} onClick={() => void loadTimeline(item.id)} className="w-full rounded-md border border-border p-3 text-left hover:bg-muted/40">
          <p className="text-sm font-medium">{item.complaint}</p><p className="mt-1 text-xs text-muted-foreground">{item.status} · {item.severity} · {new Date(item.created_at).toLocaleString()}</p>
        </button>)}</CardContent></Card>

      <Card><CardHeader><CardTitle className="text-base">Customer-safe outcome</CardTitle><CardDescription>Never expose full codes, passwords, restore tokens, or secrets.</CardDescription></CardHeader>
        <CardContent className="space-y-3 text-sm">{timeline ? <>
          <p><strong>Case:</strong> {timeline.statement?.case_id ?? timeline.case.id}</p>
          <p><strong>Plan:</strong> {timeline.statement?.plan_status ?? timeline.entitlements[0]?.status ?? "No linked plan"}</p>
          {(role === "owner" || role === "admin") && <input className={field} placeholder="Verified replacement MAC" value={newMAC} onChange={(e) => setNewMAC(e.target.value)} />}
          <p><strong>Balance:</strong> {timeline.statement ? `${formatBytes(timeline.statement.bytes_used)} used${timeline.statement.bytes_limit ? ` of ${formatBytes(timeline.statement.bytes_limit)}` : ""}` : "Unknown"}</p>
          <p><strong>Upload / download:</strong> {timeline.statement ? `${formatBytes(timeline.statement.upload_bytes)} / ${formatBytes(timeline.statement.download_bytes)}` : "Unavailable"}</p>
          <p><strong>Last accounting:</strong> {timeline.statement?.last_accounting_at ? new Date(timeline.statement.last_accounting_at).toLocaleString() : "Unavailable"}</p>
          <p><strong>Session:</strong> {timeline.statement?.session_start ? new Date(timeline.statement.session_start).toLocaleString() : "Not started"}{timeline.statement?.session_end ? ` → ${new Date(timeline.statement.session_end).toLocaleString()}${timeline.statement.session_end_confirmed ? "" : " (unconfirmed)"}` : " → still open or unconfirmed"}</p>
          <p><strong>Access expires:</strong> {timeline.statement?.access_expires_at ? new Date(timeline.statement.access_expires_at).toLocaleString() : "—"}</p>
          <p><strong>Redeem-by:</strong> {timeline.statement?.redeem_by ? new Date(timeline.statement.redeem_by).toLocaleString() : "None"} · {timeline.statement?.redeem_by_enforced ? "enforced" : "not enforced"}</p>
          <p><strong>Resolution:</strong> {timeline.case.resolution || "Not resolved"}</p>
          {timeline.voucher && <p><strong>Voucher:</strong> {String(timeline.voucher.code_hint ?? "****")} · {String(timeline.voucher.status ?? "")}</p>}
          {role === "owner" && timeline.case.voucher_id && <Button size="sm" variant="outline" disabled={busy} onClick={() => void replaceVoucher()}>Replace unused voucher</Button>}
        </> : <p className="text-muted-foreground">Select a case to prepare a customer statement.</p>}</CardContent></Card>

      {timeline && <div className="space-y-5 xl:col-span-3">
        {(timeline.recommended?.length ?? 0) > 0 && <Card><CardHeader><CardTitle className="text-base">Permitted recovery</CardTitle><CardDescription>Executable path for this complaint. Actions still require role, reason, and idempotency.</CardDescription></CardHeader>
          <CardContent className="grid gap-2 md:grid-cols-2 text-sm">{timeline.recommended?.map((item) => <div key={item.action} className="rounded border p-3"><p className="font-medium">{item.label}{item.owner_only ? " · owner" : ""}</p><p className="text-muted-foreground">{item.reason}</p></div>)}</CardContent></Card>}
        {(timeline.approvals?.some((a) => a.status === "pending") ?? false) && <Card><CardHeader><CardTitle className="text-base">Pending dual approval</CardTitle><CardDescription>A second owner must apply credits, replacements, or refund requests above policy. Redeem-by is displayed and is not enforced.</CardDescription></CardHeader>
          <CardContent className="space-y-2 text-sm">{timeline.approvals?.filter((a) => a.status === "pending").map((approval) => <div key={approval.id} className="rounded border p-3"><p>{approval.action_type} · {approval.reason}</p>{role === "owner" && <Button className="mt-2" size="sm" variant="outline" disabled={busy} onClick={() => void approve(approval.id)}>Approve as second owner</Button>}</div>)}</CardContent></Card>}
        <Card><CardHeader><CardTitle className="text-base">Evidence timeline</CardTitle><CardDescription>{timeline.case.complaint} · reported {new Date(timeline.case.reported_at).toLocaleString()} ({timeline.case.customer_timezone})</CardDescription></CardHeader>
          <CardContent className="grid gap-4 lg:grid-cols-3"><div><h3 className="mb-2 font-medium">Grants</h3>{timeline.entitlements.map((ent) => <div key={ent.id} className="mb-2 rounded border p-2 text-xs"><p>{ent.id}</p><p>{ent.status} · {formatBytes(ent.bytes_used)} used</p><div className="mt-2 flex flex-wrap gap-2">{(role === "owner" || role === "admin") && <>
            <Button size="sm" variant="outline" disabled={busy} onClick={() => void retryProvision(ent.id)}>Retry provision</Button>
            <Button size="sm" variant="outline" disabled={busy} onClick={() => void retryDelivery(ent.id)}>Retry delivery</Button>
            <Button size="sm" variant="outline" disabled={busy} onClick={() => void transferDevice(ent.id)}>Transfer device</Button>
          </>}{role === "owner" && <Button size="sm" variant="outline" disabled={busy} onClick={() => void credit(ent.id)}>Apply credit</Button>}</div></div>)}</div>
            <div><h3 className="mb-2 font-medium">Network sessions</h3>{timeline.sessions.map((s) => <div key={s.acct_unique_id} className="mb-2 rounded border p-2 text-xs"><p>{s.acct_unique_id}</p><p>{s.online ? "Fresh accounting" : s.stop_time ? `Stopped: ${s.terminate_cause || "observed"}` : "Not fresh"}</p><p>Up {formatBytes(s.input_octets)} · Down {formatBytes(s.output_octets)}</p>{!s.stop_time && (role === "owner" || role === "admin") && <Button className="mt-2" size="sm" variant="outline" disabled={busy} onClick={() => void disconnect(s)}>Disconnect this session</Button>}</div>)}</div>
            <div><h3 className="mb-2 font-medium">Case events</h3>{timeline.events.map((ev) => <div key={ev.id} className="mb-2 border-l-2 pl-2 text-xs"><p>{ev.event_type}</p><p className="text-muted-foreground">{new Date(ev.created_at).toLocaleString()} · {ev.reason || "No reason supplied"}</p></div>)}</div>
          </CardContent></Card>
        <Card><CardHeader><CardTitle className="text-base">Payment, Access, and recovery jobs</CardTitle><CardDescription>Safe evidence only; raw credentials and outbox payloads are excluded.</CardDescription></CardHeader>
          <CardContent className="grid gap-4 lg:grid-cols-3 text-xs"><div><h3 className="mb-2 font-medium">Payments and Access</h3>{timeline.payments.map((p) => <div key={p.id} className="mb-2 rounded border p-2"><p>{p.status} · {p.provider} {p.provider_reference}</p><p>{p.amount_kobo / 100} {p.currency} · {p.paid_at ? `Paid ${new Date(p.paid_at).toLocaleString()}` : "Not marked paid"}</p>{role === "owner" && <Button className="mt-2" size="sm" variant="outline" disabled={busy} onClick={() => void requestRefund(p.id, p.amount_kobo)}>Record refund request</Button>}</div>)}{timeline.refunds?.map((refund) => <div key={refund.id} className="mb-2 rounded border p-2"><p>{refund.status} · {refund.amount_kobo / 100} {refund.currency}</p><p>{refund.reason}</p></div>)}{timeline.authorizations.map((a) => <div key={`${a.entitlement_id}-${a.auth_date}`} className="mb-2 border-l-2 pl-2"><p>{a.reply}</p><p className="text-muted-foreground">{new Date(a.auth_date).toLocaleString()}</p></div>)}{timeline.payments.length === 0 && timeline.authorizations.length === 0 && <p className="text-muted-foreground">No linked payment or Access evidence.</p>}</div>
            <div><h3 className="mb-2 font-medium">Outbox</h3>{timeline.outbox.map((job) => <div key={job.id} className="mb-2 rounded border p-2"><p>{job.event_type} · {job.status}</p><p>Attempts {job.attempts}{job.failure_class ? ` · ${job.failure_class}` : ""}</p><p className="text-muted-foreground">{job.processed_at ? `Processed ${new Date(job.processed_at).toLocaleString()}` : `Next ${new Date(job.next_attempt_at).toLocaleString()}`}</p></div>)}{timeline.outbox.length === 0 && <p className="text-muted-foreground">No recovery jobs.</p>}</div>
            <div><h3 className="mb-2 font-medium">Authorization reservations</h3>{timeline.reservations.map((reservation) => <div key={reservation.id} className="mb-2 rounded border p-2"><p>{reservation.status} · {reservation.device_hint}</p><p>Last seen {new Date(reservation.last_seen_at).toLocaleString()}</p>{reservation.release_reason && <p>{reservation.release_reason}</p>}{(reservation.status === "pending" || reservation.status === "started") && (role === "owner" || role === "admin") && <Button className="mt-2" size="sm" variant="outline" disabled={busy} onClick={() => void releaseReservation(reservation.id)}>Release stale slot</Button>}</div>)}{timeline.reservations.length === 0 && <p className="text-muted-foreground">No reservations.</p>}</div>
          </CardContent></Card>
        <Card><CardHeader><CardTitle className="text-base">Append decision or recovery</CardTitle><CardDescription>Access replacement issues a linked voucher. Refund requests wait for provider evidence and never post money here.</CardDescription></CardHeader>
          <CardContent><form onSubmit={recordEvent} className="grid gap-3 md:grid-cols-2">
            <select className={field} value={eventType} onChange={(e) => setEventType(e.target.value)}>{["case.note","device.transfer_requested","voucher.replacement_requested","financial.refund_requested","delivery.retry_requested","customer.communicated"].map((v) => <option key={v}>{v}</option>)}</select>
            <select className={field} value={nextStatus} onChange={(e) => setNextStatus(e.target.value)}><option value="">Keep status</option><option value="open">Open</option><option value="pending">Pending</option><option value="resolved">Resolved</option></select>
            <input className={field} placeholder="Reason / evidence" value={reason} onChange={(e) => setReason(e.target.value)} />
            <input className={field} placeholder="Customer-safe resolution (required when resolved)" value={resolution} onChange={(e) => setResolution(e.target.value)} />
            {role === "owner" && <><select className={field} value={creditKind} onChange={(e) => setCreditKind(e.target.value)}><option value="data_bytes">Data credit (bytes)</option><option value="time_seconds">Time credit (seconds)</option></select><input className={field} inputMode="numeric" placeholder="Credit amount" value={creditAmount} onChange={(e) => setCreditAmount(e.target.value)} /></>}
            <Button disabled={busy || (role !== "owner" && role !== "admin")} type="submit">Append audited event</Button>
          </form></CardContent></Card>
      </div>}
    </div>
  </AdminShell>;
}
