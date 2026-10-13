"use client";

import type { ReactNode } from "react";
import { Copy, Fingerprint } from "lucide-react";
import { toast } from "sonner";
import type { AuditLog } from "@/lib/api";
import {
  auditChanges,
  auditMetadata,
  auditTimestampUTC,
  formatAuditValue,
} from "@/lib/audit-details";
import { AuditOutcomeBadge } from "@/components/admin/audit-outcome-badge";
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";

type DetailEvent = AuditLog & { actor_label: string };

function humanLabel(value: string) {
  return value
    .replace(/_kobo$/, " (NGN)")
    .replace(/[._]/g, " ")
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function copyEvidence(label: string, value: string) {
  void navigator.clipboard.writeText(value).then(
    () => toast.success(`${label} copied`),
    () => toast.error("Could not copy. Try selecting the text instead."),
  );
}

function CopyValue({ label, value }: { label: string; value?: string | null }) {
  if (!value)
    return <span className="text-muted-foreground">Not recorded</span>;
  return (
    <div className="flex min-w-0 items-start gap-2">
      <code className="min-w-0 flex-1 break-all text-xs leading-6">
        {value}
      </code>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        className="shrink-0"
        aria-label={`Copy ${label}`}
        title={`Copy ${label}`}
        onClick={() => copyEvidence(label, value)}
      >
        <Copy className="size-3.5" />
      </Button>
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="mb-1 text-xs font-medium uppercase tracking-wider text-muted-foreground">
        {label}
      </dt>
      <dd className="break-words text-sm">{children}</dd>
    </div>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3 border-t pt-5">
      <h3 className="text-xs font-semibold uppercase tracking-wider">
        {title}
      </h3>
      {children}
    </section>
  );
}

export function AuditEventDetails({
  event,
  events,
  onSelect,
  onClose,
}: {
  event: DetailEvent | null;
  events: DetailEvent[];
  onSelect: (event: DetailEvent) => void;
  onClose: () => void;
}) {
  const metadata = event ? auditMetadata(event) : {};
  const changes = auditChanges(metadata);
  const related = event?.request_id
    ? events.filter(
        (item) => item.id !== event.id && item.request_id === event.request_id,
      )
    : [];
  const outcome = event?.outcome || "success";
  const evidence = event
    ? {
        ...event,
        metadata,
        details: event.details
          ? auditMetadata({ details: event.details })
          : undefined,
      }
    : null;

  return (
    <Sheet open={!!event} onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side="right"
        className="flex flex-col data-[side=right]:w-full data-[side=right]:sm:max-w-xl"
      >
        <SheetHeader className="gap-3 border-b pr-16 text-left">
          <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <Fingerprint className="size-4" /> Audit event
          </div>
          <SheetTitle>
            {event ? humanLabel(event.action) : "Event details"}
          </SheetTitle>
          <SheetDescription>
            Actor, outcome, resource, and recorded evidence for this event.
          </SheetDescription>
        </SheetHeader>
        {event && (
          <div className="min-h-0 flex-1 space-y-6 overflow-y-auto p-8">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <AuditOutcomeBadge outcome={outcome} />
              <Button
                variant="outline"
                onClick={() =>
                  copyEvidence("Event JSON", JSON.stringify(evidence, null, 2))
                }
              >
                <Copy className="size-3.5" /> Copy event JSON
              </Button>
            </div>
            <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field label="Recorded at (UTC)">
                <time dateTime={event.created_at} className="font-mono text-xs">
                  {auditTimestampUTC(event.created_at)}
                </time>
              </Field>
              <Field label="Your local time">
                <time dateTime={event.created_at}>
                  {new Date(event.created_at).toLocaleString(undefined, {
                    dateStyle: "medium",
                    timeStyle: "long",
                  })}
                </time>
              </Field>
              <div className="sm:col-span-2">
                <Field label="Action">
                  <CopyValue label="action" value={event.action} />
                </Field>
              </div>
            </dl>
            {event.reason && (
              <Alert
                variant={outcome === "failure" ? "destructive" : "default"}
              >
                <AlertTitle>
                  {outcome === "denied"
                    ? "Why access was denied"
                    : "Recorded reason"}
                </AlertTitle>
                <AlertDescription>
                  <p>{humanLabel(event.reason.toLowerCase())}</p>
                  <CopyValue label="reason code" value={event.reason} />
                </AlertDescription>
              </Alert>
            )}
            <Section title="Actor & resource">
              <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <Field label="Actor">
                  <p className="font-medium">{event.actor_label}</p>
                  <p className="mt-0.5 text-xs capitalize text-muted-foreground">
                    {event.actor_type || "Type not recorded"}
                  </p>
                </Field>
                <Field label="Resource type">
                  {event.entity_type || event.target_type || "Not recorded"}
                </Field>
                {event.actor_email && (
                  <Field label="Actor email">
                    <CopyValue label="actor email" value={event.actor_email} />
                  </Field>
                )}
                {event.actor_user_id && (
                  <Field label="User ID">
                    <CopyValue label="user ID" value={event.actor_user_id} />
                  </Field>
                )}
                {event.actor_agent_id && (
                  <Field label="Agent ID">
                    <CopyValue label="agent ID" value={event.actor_agent_id} />
                  </Field>
                )}
                {event.actor_device_id && (
                  <Field label="Device / router ID">
                    <CopyValue
                      label="device ID"
                      value={event.actor_device_id}
                    />
                  </Field>
                )}
                <div className="sm:col-span-2">
                  <Field label="Resource ID">
                    <CopyValue
                      label="resource ID"
                      value={event.entity_id || event.target_id}
                    />
                  </Field>
                </div>
              </dl>
            </Section>
            <Section title="Request & source">
              <dl className="space-y-3">
                <Field label="Source IP">
                  <CopyValue label="source IP" value={event.ip} />
                </Field>
                <Field label="Request ID">
                  <CopyValue label="request ID" value={event.request_id} />
                </Field>
                <Field label="User agent">
                  <p className="break-all text-xs leading-relaxed">
                    {event.user_agent || "Not recorded"}
                  </p>
                </Field>
              </dl>
              <p className="text-xs leading-relaxed text-muted-foreground">
                Use the request ID to correlate this event with API access logs.
                Background tasks and older events may have no request context.
              </p>
              {event.request_id && (
                <div className="space-y-2 border-t pt-3">
                  <h4 className="text-xs font-semibold">
                    Other events in this request · {related.length} loaded
                  </h4>
                  {related.length ? (
                    related.map((item) => (
                      <Button
                        variant="ghost"
                        size="sm"
                        key={item.id}
                        type="button"
                        className="h-auto w-full flex-wrap justify-between gap-2 px-0 py-2 text-left font-normal normal-case tracking-normal"
                        onClick={() => onSelect(item)}
                      >
                        <span className="font-mono">{item.action}</span>
                        <span className="capitalize text-muted-foreground">
                          {item.outcome || "success"}
                        </span>
                      </Button>
                    ))
                  ) : (
                    <p className="text-xs text-muted-foreground">
                      No other matching events in the loaded records.
                    </p>
                  )}
                </div>
              )}
            </Section>
            <Section title="Recorded changes">
              {changes.length ? (
                <div className="space-y-3">
                  {changes.map((change) => (
                    <div key={change.key} className="border-b py-3">
                      <h4 className="mb-2 text-xs font-semibold">
                        {humanLabel(change.key)}
                      </h4>
                      <dl className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        <Field label="Before">
                          <pre className="whitespace-pre-wrap break-all font-mono text-xs text-muted-foreground">
                            {formatAuditValue(change.before, change.key)}
                          </pre>
                        </Field>
                        <Field label="After">
                          <pre className="whitespace-pre-wrap break-all font-mono text-xs">
                            {formatAuditValue(change.after, change.key)}
                          </pre>
                        </Field>
                      </dl>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {metadata.before || metadata.after
                    ? "No differences available in the recorded snapshots after redaction."
                    : "Before and after values were not recorded for this event."}
                </p>
              )}
            </Section>
            <Section title="Event context">
              {Object.keys(metadata).length ? (
                <dl className="divide-y">
                  {Object.entries(metadata)
                    .filter(
                      ([key]) =>
                        !changes.length ||
                        (key !== "before" && key !== "after"),
                    )
                    .map(([key, value]) => (
                      <div key={key} className="py-3">
                        <Field label={humanLabel(key)}>
                          <pre className="whitespace-pre-wrap break-all font-mono text-xs leading-relaxed">
                            {formatAuditValue(value, key)}
                          </pre>
                        </Field>
                      </div>
                    ))}
                </dl>
              ) : (
                <p className="text-sm text-muted-foreground">
                  No additional context was recorded.
                </p>
              )}
              <p className="text-xs text-muted-foreground">
                Credential fields are redacted. Masked hints and recorded
                identifiers remain available for investigation.
              </p>
            </Section>
            <Section title="Record integrity">
              <div className="flex items-center gap-2 text-sm font-medium">
                <Fingerprint className="size-4 text-muted-foreground" />
                {event.row_hash
                  ? "Hash-chain evidence recorded"
                  : "Hash-chain evidence unavailable"}
              </div>
              <p className="text-xs leading-relaxed text-muted-foreground">
                {event.row_hash
                  ? "These hashes identify the stored chain evidence. This view does not verify the chain or certify this event as untampered."
                  : "This event has no hash evidence available. Its integrity cannot be assessed from this view."}
              </p>
              <dl className="space-y-3">
                <Field label="Event ID">
                  <CopyValue label="event ID" value={event.id} />
                </Field>
                <Field label="Chain sequence">
                  <CopyValue label="chain sequence" value={event.seq} />
                </Field>
                <Field label="Row hash (SHA-256)">
                  <CopyValue label="row hash" value={event.row_hash} />
                </Field>
                <Field label="Previous hash (SHA-256)">
                  {event.prev_hash === "" && event.row_hash ? (
                    "Start of chain"
                  ) : (
                    <CopyValue label="previous hash" value={event.prev_hash} />
                  )}
                </Field>
              </dl>
            </Section>
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
