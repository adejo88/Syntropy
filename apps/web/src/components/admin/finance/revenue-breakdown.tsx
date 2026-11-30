"use client";

import { useEffect, useState } from "react";
import { financeRequest, money } from "@/lib/finance";
import type { RevenueReport } from "@/lib/api";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { BarChart3, Calendar, Layers, MapPin, Package, ShoppingCart } from "lucide-react";

export function RevenueBreakdown({
  token,
  query,
}: {
  token: string;
  query: string;
}) {
  const [group, setGroup] = useState("day");
  const [report, setReport] = useState<RevenueReport | null>(null);
  const [error, setError] = useState("");
  // Loading is derived: true until the response for the current inputs lands,
  // so the effect never has to set it synchronously.
  const [loadedKey, setLoadedKey] = useState<string | null>(null);

  const dimensions = [
    { id: "day", label: "By Day", icon: Calendar },
    { id: "site", label: "By Site / Router", icon: MapPin },
    { id: "package", label: "By Package Plan", icon: Package },
    { id: "channel", label: "By Sales Channel", icon: ShoppingCart },
  ];

  const fetchKey = JSON.stringify([token, query, group]);
  const loading = loadedKey !== fetchKey;

  useEffect(() => {
    let active = true;
    financeRequest<RevenueReport>(
      token,
      `/v1/reports/revenue?${query}&group_by=${group}&tz=Africa/Lagos`,
    )
      .then((r) => {
        if (active) {
          setReport(r);
          setError("");
        }
      })
      .catch((e) => {
        if (active) setError(e.message);
      })
      .finally(() => {
        if (active) setLoadedKey(fetchKey);
      });
    return () => {
      active = false;
    };
  }, [token, fetchKey, query, group]);

  const rows = report?.rows || [];
  const totalAmount = rows.reduce((s, r) => s + Math.max(0, r.amount_kobo), 0);
  const maximum = Math.max(1, ...rows.map((r) => Math.abs(r.amount_kobo)));

  return (
    <Card className="border-border/80 bg-card/60 backdrop-blur-xs">
      <CardHeader className="border-b border-border/40 pb-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="space-y-0.5">
            <div className="flex items-center gap-2">
              <BarChart3 className="size-4 text-primary" />
              <CardTitle className="text-sm font-semibold tracking-wider uppercase">
                Earned Revenue Breakdown & Segmentation
              </CardTitle>
            </div>
            <CardDescription className="text-xs text-muted-foreground">
              Delivered service volume sliced across operational dimensions
            </CardDescription>
          </div>

          {/* Dimension Toggle Segment */}
          <div className="flex flex-wrap gap-1 p-1 bg-muted/40 border border-border/60">
            {dimensions.map((dim) => {
              const Icon = dim.icon;
              const isActive = group === dim.id;
              return (
                <button
                  key={dim.id}
                  type="button"
                  onClick={() => setGroup(dim.id)}
                  className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium uppercase tracking-wider transition-colors cursor-pointer ${
                    isActive
                      ? "bg-card text-foreground shadow-xs border border-border/60"
                      : "text-muted-foreground hover:text-foreground hover:bg-muted/30"
                  }`}
                >
                  <Icon className="size-3.5" />
                  <span>{dim.label}</span>
                </button>
              );
            })}
          </div>
        </div>
      </CardHeader>

      <CardContent className="pt-5 space-y-5">
        {error ? (
          <div className="p-4 border border-destructive/40 bg-destructive/10 text-destructive text-sm font-mono">
            {error}
          </div>
        ) : loading ? (
          <div className="py-12 text-center text-xs text-muted-foreground font-mono space-y-2">
            <div className="inline-block size-5 border-2 border-primary border-t-transparent animate-spin" />
            <p>Aggregating earned revenue dimensions…</p>
          </div>
        ) : rows.length === 0 ? (
          <div className="py-10 text-center border border-dashed border-border/60 p-6 space-y-1.5">
            <p className="text-sm font-medium text-foreground">No Earned Revenue in Period</p>
            <p className="text-xs text-muted-foreground">
              No service validity delivery occurred within the selected dates.
            </p>
          </div>
        ) : (
          <div className="space-y-4">
            {rows.map((row) => {
              const share = totalAmount > 0 ? Math.round((Math.max(0, row.amount_kobo) / totalAmount) * 100) : 0;
              const barWidth = `${Math.min(100, Math.max(3, (Math.abs(row.amount_kobo) / maximum) * 100))}%`;

              return (
                <div key={row.key} className="space-y-1.5 group">
                  <div className="flex items-center justify-between text-xs font-mono">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-foreground group-hover:text-primary transition-colors">
                        {row.key}
                      </span>
                      <span className="text-[10px] text-muted-foreground">
                        ({share}% of total)
                      </span>
                    </div>
                    <span className="tabular-nums font-semibold text-foreground">
                      {money(row.amount_kobo)}
                    </span>
                  </div>

                  {/* Progress Bar Container */}
                  <div className="h-2 w-full bg-muted/40 overflow-hidden border border-border/40">
                    <div
                      className={`h-full transition-all duration-300 ${
                        row.amount_kobo < 0 ? "bg-destructive" : "bg-primary"
                      }`}
                      style={{ width: barWidth }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        )}

        <div className="border-t border-border/30 pt-3 flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted-foreground font-mono">
          <span>
            Straight-line recognized revenue net of processed refunds. Unassigned refunds surface as adjustment lines.
          </span>
          {rows.length > 0 && (
            <span>
              Total Segmented: <strong className="text-foreground">{money(totalAmount)}</strong>
            </span>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
