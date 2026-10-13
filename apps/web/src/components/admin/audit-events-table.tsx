"use client";

import { ArrowUpRight } from "lucide-react";
import type { AuditLog } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { DataTable } from "@/components/data-table/data-table";
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header";
import { createDataTableColumns } from "@/components/data-table/features";
import { AuditOutcomeBadge } from "@/components/admin/audit-outcome-badge";

export type AuditTableRow = AuditLog & {
  action_family: string;
  actor_label: string;
  target_label: string;
  metadata_text: string;
};

const cols = createDataTableColumns<AuditTableRow>();

export function AuditEventsTable({
  rows,
  loading,
  error,
  onSelect,
}: {
  rows: AuditTableRow[];
  loading: boolean;
  error: boolean;
  onSelect: (row: AuditTableRow) => void;
}) {
  return (
    <DataTable
      variant="flat"
      columns={cols.columns([
        cols.accessor("created_at", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Time" />
          ),
          cell: ({ row }) => (
            <Button
              variant="link"
              size="sm"
              className="h-auto justify-start px-0 text-left font-mono text-xs font-normal normal-case tracking-normal"
              onClick={() => onSelect(row.original)}
              aria-label={`Open ${row.original.action} event at ${row.original.created_at}`}
            >
              <time
                dateTime={row.original.created_at}
                title={new Date(row.original.created_at).toLocaleString()}
                className="whitespace-nowrap font-mono text-xs tabular-nums"
              >
                {new Date(row.original.created_at).toLocaleString(undefined, {
                  month: "short",
                  day: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                  second: "2-digit",
                })}
              </time>
            </Button>
          ),
        }),
        cols.accessor("actor_label", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Actor" />
          ),
          cell: ({ row }) => (
            <div className="max-w-48">
              <p className="truncate text-sm" title={row.original.actor_label}>
                {row.original.actor_label}
              </p>
              {row.original.actor_email &&
              row.original.actor_email !== row.original.actor_label ? (
                <p
                  className="truncate text-xs text-muted-foreground"
                  title={row.original.actor_email}
                >
                  {row.original.actor_email}
                </p>
              ) : row.original.actor_type &&
                row.original.actor_type.toLowerCase() !==
                  row.original.actor_label.toLowerCase() ? (
                <p className="text-xs capitalize text-muted-foreground">
                  {row.original.actor_type}
                </p>
              ) : null}
            </div>
          ),
        }),
        cols.accessor("action", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Action" />
          ),
          cell: ({ row }) => (
            <span className="font-mono text-xs">{row.original.action}</span>
          ),
        }),
        cols.accessor("outcome", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Outcome" />
          ),
          cell: ({ row }) => (
            <div>
              <AuditOutcomeBadge outcome={row.original.outcome} />
              {row.original.reason && (
                <p
                  className="mt-1 max-w-44 truncate text-xs text-muted-foreground"
                  title={row.original.reason}
                >
                  {row.original.reason.toLowerCase().replaceAll("_", " ")}
                </p>
              )}
            </div>
          ),
        }),
        cols.accessor("target_label", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Resource" />
          ),
          cell: ({ row }) => {
            const id = row.original.entity_id || row.original.target_id;
            return (
              <div>
                <p className="text-sm">
                  {row.original.entity_type ||
                    row.original.target_type ||
                    "Not recorded"}
                </p>
                {id && (
                  <p
                    className="mt-0.5 font-mono text-xs text-muted-foreground"
                    title={id}
                  >
                    {id.slice(0, 8)}…{id.slice(-4)}
                  </p>
                )}
              </div>
            );
          },
        }),
        cols.accessor("ip", {
          header: ({ column }) => (
            <DataTableColumnHeader column={column} title="Source IP" />
          ),
          cell: ({ row }) => (
            <span className="font-mono text-xs text-muted-foreground">
              {row.original.ip || "—"}
            </span>
          ),
        }),
        cols.display({
          id: "details",
          header: () => <span className="sr-only">Event details</span>,
          cell: ({ row }) => (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => onSelect(row.original)}
              aria-label={`View details for ${row.original.action} at ${row.original.created_at}`}
            >
              Details <ArrowUpRight className="size-3.5" />
            </Button>
          ),
        }),
      ])}
      columnLabels={{
        created_at: "Time",
        actor_label: "Actor",
        action: "Action",
        outcome: "Outcome",
        target_label: "Resource",
        ip: "Source IP",
      }}
      data={rows}
      loading={loading}
      searchKeys={[
        "action",
        "actor_label",
        "actor_email",
        "actor_user_id",
        "actor_agent_id",
        "actor_device_id",
        "entity_type",
        "target_label",
        "ip",
        "metadata_text",
        "reason",
        "request_id",
      ]}
      searchPlaceholder="Search actor, action, resource, IP…"
      facets={[
        {
          columnId: "action_family",
          title: "Action",
          options: [
            { label: "Payment", value: "payment" },
            { label: "Wallet", value: "wallet" },
            { label: "Package", value: "package" },
            { label: "Fleet", value: "fleet" },
            { label: "Users", value: "users" },
            { label: "Policy", value: "policy" },
            { label: "Auth", value: "auth" },
            { label: "Access & sessions", value: "access" },
            { label: "System & jobs", value: "system" },
            { label: "Privacy", value: "privacy" },
            { label: "Other", value: "other" },
          ],
        },
        {
          columnId: "actor_type",
          title: "Actor",
          options: [
            { label: "User", value: "user" },
            { label: "Agent", value: "agent" },
            { label: "System", value: "system" },
            { label: "Device", value: "device" },
          ],
        },
      ]}
      getRowId={(row) => row.id}
      emptyMessage={
        error
          ? "Audit events are unavailable. Try refreshing."
          : "No matching events. Try changing your filters or time range."
      }
    />
  );
}
