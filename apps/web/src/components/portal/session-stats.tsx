"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  ArrowDownCircle,
  ArrowUpCircle,
  CheckCircle2,
  Clock,
  Copy,
  Gauge,
  HardDrive,
  Loader2,
  RefreshCw,
  Search,
  ShieldAlert,
  Smartphone,
  Sparkles,
  Ticket,
  Zap,
} from "lucide-react";
import {
  formatBytes,
  formatTimeComponents,
  type SessionStats,
} from "@/lib/api";
import { isDefaultOrDarkAccent } from "@/components/portal/portal-chrome";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { sessionStateLabel, usageIsKnown } from "@/lib/session-state";

export type SessionStatsCardProps = {
  stats: SessionStats | null;
  slug: string;
  accent?: string;
  loading?: boolean;
  onRefresh?: () => void;
  lastUpdated?: Date | null;
  mac?: string;
  onLookup?: (codeOrToken: string) => Promise<void>;
  lookupError?: string | null;
  lookupBusy?: boolean;
};

function parseRateLimit(rateLimit: string | null | undefined): { up: string; down: string } | null {
  if (!rateLimit) return null;
  const parts = rateLimit.split("/");
  if (parts.length >= 2) {
    return {
      up: parts[0].trim(),
      down: parts[1].split(" ")[0].trim(),
    };
  }
  return { up: rateLimit, down: rateLimit };
}

function VoucherGrantHistory({ grants }: { grants?: SessionStats["grants"] }) {
  if (!grants?.length) return null;
  return (
    <div className="rounded-none border border-border/70 bg-card/60 p-4 sm:p-5 space-y-3">
      <h3 className="text-xs font-medium text-muted-foreground">Voucher grants</h3>
      <div className="space-y-2">
        {grants.map((grant) => {
          const known = usageIsKnown(grant.usage_freshness, grant.bytes_used);
          return (
            <div key={grant.entitlement_id} className="flex items-start justify-between gap-3 text-xs border-t border-border/40 pt-2 first:border-0 first:pt-0">
              <div>
                <p className="font-medium">{grant.plan_name || "Access grant"}</p>
                <p className="text-muted-foreground">
                  {grant.status}{grant.expires_at ? ` · ${new Date(grant.expires_at).toLocaleString()}` : ""}
                </p>
              </div>
              <span className="font-mono whitespace-nowrap">{known ? `${formatBytes(grant.bytes_used ?? 0)} used` : "Usage unknown"}</span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function SessionStatsCard({
  stats,
  slug,
  accent = "#18181b",
  loading = false,
  onRefresh,
  lastUpdated,
  mac,
  onLookup,
  lookupError,
  lookupBusy = false,
}: SessionStatsCardProps) {
  const isCustomAccent = Boolean(accent && !isDefaultOrDarkAccent(accent));
  // Local second-by-second ticker between API polls
  const [countdown, setCountdown] = useState<number | null>(
    stats?.seconds_remaining ?? null,
  );
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [manualCode, setManualCode] = useState("");

  // Re-seed the local ticker when a poll brings a new remaining time
  // (adjusting state during render rather than in an effect).
  const polledRemaining = stats?.seconds_remaining ?? null;
  const [seededFrom, setSeededFrom] = useState(polledRemaining);
  if (polledRemaining !== seededFrom) {
    setSeededFrom(polledRemaining);
    setCountdown(polledRemaining);
  }

  useEffect(() => {
    if (countdown === null || countdown <= 0) return;
    const interval = setInterval(() => {
      setCountdown((prev) => (prev !== null && prev > 0 ? prev - 1 : 0));
    }, 1000);
    return () => clearInterval(interval);
  }, [countdown]);

  const copyToClipboard = (text: string, key: string) => {
    if (!text) return;
    void navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(null), 2000);
  };

  const handleLookupSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!manualCode.trim() || !onLookup) return;
    void onLookup(manualCode.trim());
  };

  if (!stats) {
    return (
      <div className="space-y-4">
        <div className="h-64 animate-pulse rounded-none border border-border/60 bg-card/40 p-6" />
        <div className="h-40 animate-pulse rounded-none border border-border/60 bg-card/40 p-6" />
      </div>
    );
  }

  const isConnected = stats.connected;
  const isGrace = stats.status === "grace";
  const isUnlimitedData = stats.bytes_limit == null;
  const usageKnown = usageIsKnown(stats.usage_freshness, stats.bytes_used);

  // Data Calculations
  const bytesUsed = stats.bytes_used ?? 0;
  const bytesLimit = stats.bytes_limit ?? 0;
  const bytesRemaining = !usageKnown
    ? null
    : stats.bytes_remaining ??
      (isUnlimitedData ? null : Math.max(0, bytesLimit - bytesUsed));
  const dataPercent =
    !usageKnown || isUnlimitedData || bytesLimit <= 0
      ? 0
      : Math.min(100, Math.max(0, (bytesUsed / bytesLimit) * 100));

  // Time Calculations
  const totalDuration = stats.seconds_total || 3600;
  const remainingSecs = countdown ?? 0;
  const timePercent =
    totalDuration > 0
      ? Math.min(100, Math.max(0, (remainingSecs / totalDuration) * 100))
      : 100;
  const timeComp = formatTimeComponents(remainingSecs);

  // Speed Limit Breakdown (e.g. "5M/10M" -> Upload 5M, Download 10M)
  // Plain derivation (no hook): this runs after an early return, and the
  // string split is too cheap to memoize.
  const rateLimitParts = parseRateLimit(stats.rate_limit);

  if (!isConnected) {
    return (
      <div className="space-y-4">
        {/* Main Card with Notice and Lookup Entry */}
        <div className="rounded-none border border-border/80 bg-card/60 p-5 sm:p-6 space-y-6">
          {/* Header */}
          <div className="space-y-1">
            <h2 className="text-base font-semibold text-foreground">
              Session Status
            </h2>
            <p className="text-xs text-muted-foreground">
              Verify your active balance or look up a voucher code.
            </p>
          </div>

          {/* Notice Box */}
          <div className="rounded-none bg-background/80 p-4 border border-border/60 flex items-center justify-between transition-colors">
            <div className="flex items-center gap-3">
              <ShieldAlert className="size-5 text-amber-500 shrink-0" />
              <div>
                <p className="text-xs font-semibold text-foreground">
                  No Active Session
                </p>
                <p className="text-xs text-muted-foreground mt-0.5">
                  Device lease not detected automatically for this browser.
                </p>
              </div>
            </div>
          </div>

          {/* Manual Code / Token Lookup Entry */}
          {onLookup && (
            <form onSubmit={handleLookupSubmit} className="space-y-4">
              <div className="space-y-1.5">
                <label className="text-xs font-medium text-foreground">
                  Voucher or Restore Code
                </label>

                <input
                  type="text"
                  value={manualCode}
                  onChange={(e) => setManualCode(e.target.value.toUpperCase())}
                  placeholder="ENTER VOUCHER OR CODE"
                  className="h-12 w-full rounded-none bg-background/80 border border-border/40 px-3.5 text-sm font-mono tracking-wider uppercase text-foreground placeholder:text-muted-foreground/40 shadow-none focus:border-emerald-500 focus:outline-none focus:ring-1 focus:ring-emerald-500 transition-colors"
                  disabled={lookupBusy}
                />

                {lookupError && (
                  <p className="text-xs text-destructive font-medium">
                    {lookupError}
                  </p>
                )}
              </div>

              {/* Primary Action Button */}
              <Button
                type="submit"
                disabled={lookupBusy || !manualCode.trim()}
                className="h-12 w-full rounded-none bg-emerald-600 hover:bg-emerald-500 text-white text-sm font-semibold normal-case flex items-center justify-center gap-2 shadow-none transition-colors"
              >
                {lookupBusy ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    <span>Searching…</span>
                  </>
                ) : (
                  <>
                    <Search className="size-4" />
                    <span>Check Session Stats</span>
                  </>
                )}
              </Button>
            </form>
          )}

          {/* Quick Nav Links */}
          <div className="pt-2 border-t border-border/30 flex flex-col sm:flex-row gap-2">
            <Link
              href={`/p/${slug}?tab=voucher${mac ? `&mac=${encodeURIComponent(mac)}` : ""}`}
              className="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-none bg-background/80 border border-border/40 px-4 text-xs font-medium text-foreground hover:bg-muted/50 transition-colors"
            >
              <Ticket className="size-3.5" />
              <span>Redeem Voucher</span>
            </Link>
            <Link
              href={`/p/${slug}?tab=plans${mac ? `&mac=${encodeURIComponent(mac)}` : ""}`}
              className="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-none bg-background/80 border border-border/40 px-4 text-xs font-medium text-foreground hover:bg-muted/50 transition-colors"
            >
              <Zap className="size-3.5" />
              <span>Buy Internet Plan</span>
            </Link>
          </div>
        </div>
        <VoucherGrantHistory grants={stats.grants} />
      </div>
    );
  }

  return (
    <div className="space-y-3.5">
      {/* 1. Header Status Bar */}
      <div className="flex items-center justify-between gap-3 px-0.5">
        <div className="flex items-center gap-2">
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-none px-2.5 py-0.5 text-[10px] font-mono font-semibold uppercase tracking-wider border",
              isGrace
                ? "bg-amber-500/10 text-amber-500 dark:text-amber-400 border-amber-500/30"
                : stats.online
                  ? "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30"
                  : "bg-teal-500/10 text-teal-600 dark:text-teal-400 border-teal-500/30",
            )}
          >
            <span className="relative flex size-2">
              <span
                className={cn(
                  "absolute inline-flex size-full animate-ping rounded-full opacity-75",
                  isGrace ? "bg-amber-400" : "bg-emerald-400",
                )}
              />
              <span
                className={cn(
                  "relative inline-flex size-2 rounded-full",
                  isGrace ? "bg-amber-500" : "bg-emerald-500",
                )}
              />
            </span>
            <span>
              {isGrace
                ? "Grace Access (5m)"
                : sessionStateLabel(stats.network_state, stats.online) === "Online"
                  ? "Connected & Online"
                  : sessionStateLabel(stats.network_state, stats.online)}
            </span>
          </span>

          {stats.fup_active && (
            <span className="inline-flex items-center gap-1 rounded-none bg-orange-500/10 border border-orange-500/20 px-2.5 py-0.5 text-[10px] font-mono font-semibold uppercase tracking-wider text-orange-600 dark:text-orange-400">
              <Activity className="size-3" />
              <span>FUP Throttled</span>
            </span>
          )}
        </div>

        {onRefresh && (
          <button
            type="button"
            onClick={onRefresh}
            disabled={loading}
            className="inline-flex h-8 items-center gap-1.5 rounded-none border border-border/60 bg-card/60 px-2.5 text-xs font-medium text-muted-foreground hover:bg-muted/60 transition-all active:scale-95 disabled:opacity-50"
            title="Refresh counters"
          >
            <RefreshCw
              className={cn("size-3", loading && "animate-spin text-primary")}
            />
            <span className="hidden sm:inline">Refresh</span>
          </button>
        )}
      </div>

      {/* 2. Time Remaining Card */}
      <div className="rounded-none border border-border/70 bg-card/60 p-4 sm:p-5">
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div className="text-center sm:text-left space-y-1">
            <div className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
              <Clock className="size-3.5" />
              <span>Time Remaining</span>
            </div>

            <div className="flex items-baseline justify-center sm:justify-start gap-1 font-mono">
              {timeComp.days > 0 && (
                <div className="flex items-baseline gap-0.5">
                  <span className="text-3xl font-bold text-foreground">
                    {timeComp.days}
                  </span>
                  <span className="text-xs font-medium text-muted-foreground mr-1.5">
                    d
                  </span>
                </div>
              )}
              <div className="flex items-baseline gap-0.5">
                <span className="text-3xl font-bold text-foreground">
                  {String(timeComp.hours).padStart(2, "0")}
                </span>
                <span className="text-xs font-medium text-muted-foreground mr-1">
                  h
                </span>
              </div>
              <span className="text-xl font-bold text-muted-foreground/40">:</span>
              <div className="flex items-baseline gap-0.5">
                <span className="text-3xl font-bold text-foreground">
                  {String(timeComp.minutes).padStart(2, "0")}
                </span>
                <span className="text-xs font-medium text-muted-foreground mr-1">
                  m
                </span>
              </div>
              <span className="text-xl font-bold text-muted-foreground/40">:</span>
              <div className="flex items-baseline gap-0.5">
                <span
                  className={cn("text-3xl font-bold", !isCustomAccent && "text-foreground")}
                  style={isCustomAccent ? { color: accent } : undefined}
                >
                  {String(timeComp.seconds).padStart(2, "0")}
                </span>
                <span className="text-xs font-medium text-muted-foreground">s</span>
              </div>
            </div>

            <p className="text-xs font-medium text-muted-foreground pt-0.5">
              Plan: <strong className="text-foreground">{stats.plan_name || "High-Speed Access"}</strong>
            </p>
          </div>

          {/* Circular Progress Gauge */}
          <div className="relative flex size-20 shrink-0 items-center justify-center mx-auto sm:mx-0">
            <svg className="size-full -rotate-90" viewBox="0 0 36 36">
              <path
                className="text-muted"
                strokeWidth="3.5"
                stroke="currentColor"
                fill="none"
                d="M18 2.0845 a 15.9155 15.9155 0 0 1 0 31.831 a 15.9155 15.9155 0 0 1 0 -31.831"
              />
              <path
                strokeDasharray={`${timePercent}, 100`}
                strokeWidth="3.5"
                strokeLinecap="round"
                stroke={isCustomAccent ? accent : "currentColor"}
                fill="none"
                className={cn("transition-all duration-1000 ease-out", !isCustomAccent && "text-emerald-500")}
                d="M18 2.0845 a 15.9155 15.9155 0 0 1 0 31.831 a 15.9155 15.9155 0 0 1 0 -31.831"
              />
            </svg>
            <div className="absolute flex flex-col items-center justify-center text-center">
              <span className="text-xs font-bold text-foreground">
                {Math.round(timePercent)}%
              </span>
              <span className="text-[9px] font-medium text-muted-foreground">
                Left
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* 3. Data Allowance & Quota Card */}
      <div className="rounded-none border border-border/70 bg-card/60 p-4 sm:p-5 space-y-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5">
            <HardDrive
              className={cn("size-3.5", !isCustomAccent && "text-foreground")}
              style={isCustomAccent ? { color: accent } : undefined}
            />
            <h4 className="text-xs font-medium text-muted-foreground">
              Data Allowance
            </h4>
          </div>
          <span className="text-xs font-semibold text-foreground">
            {isUnlimitedData
              ? "Unlimited Data Plan"
              : usageKnown
                ? `${formatBytes(bytesUsed)} of ${formatBytes(bytesLimit)}`
                : "Usage unknown"}
          </span>
        </div>

        {/* Linear Progress Bar */}
        <div className="relative h-2 w-full overflow-hidden rounded-none bg-muted">
          <div
            className={cn(
              "h-full rounded-none transition-all duration-500 ease-out",
              isUnlimitedData && !isCustomAccent
                ? "bg-foreground"
                : dataPercent > 90
                  ? "bg-destructive"
                  : dataPercent > 75
                    ? "bg-amber-500"
                    : "bg-emerald-500",
            )}
            style={{
              width: isUnlimitedData ? "100%" : usageKnown ? `${Math.max(3, dataPercent)}%` : "0%",
              backgroundColor: isUnlimitedData && isCustomAccent ? accent : undefined,
            }}
          />
        </div>

        {/* Data Meta Stats */}
        <div className="flex items-center justify-between text-xs text-muted-foreground pt-0.5">
          <span>Used: {usageKnown ? formatBytes(bytesUsed) : "Unknown"}</span>
          <span>
            {isUnlimitedData
              ? "No quota limit"
              : `Remaining: ${usageKnown && bytesRemaining != null ? formatBytes(bytesRemaining) : "Unknown"}`}
          </span>
        </div>
      </div>

      <VoucherGrantHistory grants={stats.grants} />

      {/* 4. Live Bandwidth & Throughput Card */}
      <div className="rounded-none border border-border/70 bg-card/60 p-4 sm:p-5 space-y-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5">
            <Gauge className="size-3.5 text-primary" />
            <h4 className="text-xs font-medium text-muted-foreground">
              Network Throughput
            </h4>
          </div>
          <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
            <Zap className="size-3 text-amber-500" />
            {rateLimitParts ? `${rateLimitParts.down} Max` : "Burstable"}
          </span>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
          <div className="rounded-none border border-border/60 bg-muted/20 p-2.5 text-left">
            <div className="flex items-center gap-1 text-muted-foreground text-[10px] font-medium">
              <ArrowDownCircle className="size-3 text-emerald-500" />
              <span>Download</span>
            </div>
            <p className="mt-1 text-xs font-semibold text-foreground font-mono">
              {usageKnown ? formatBytes(stats.output_octets ?? bytesUsed) : "Unknown"}
            </p>
          </div>

          <div className="rounded-none border border-border/60 bg-muted/20 p-2.5 text-left">
            <div className="flex items-center gap-1 text-muted-foreground text-[10px] font-medium">
              <ArrowUpCircle className="size-3 text-sky-500" />
              <span>Upload</span>
            </div>
            <p className="mt-1 text-xs font-semibold text-foreground font-mono">
              {usageKnown ? formatBytes(stats.input_octets ?? 0) : "Unknown"}
            </p>
          </div>

          <div className="col-span-2 sm:col-span-1 rounded-none border border-border/60 bg-muted/20 p-2.5 text-left">
            <div className="flex items-center gap-1 text-muted-foreground text-[10px] font-medium">
              <Activity className="size-3 text-primary" />
              <span>Speed Tier</span>
            </div>
            <p className="mt-1 text-xs font-semibold text-foreground truncate font-mono">
              {stats.rate_limit || "Unrestricted"}
            </p>
          </div>
        </div>
      </div>

      {/* 5. Device Connection Specs Card */}
      <div className="rounded-none border border-border/70 bg-card/60 p-4 sm:p-5 space-y-2.5">
        <h4 className="text-xs font-medium text-muted-foreground flex items-center gap-1.5">
          <Smartphone className="size-3.5 text-muted-foreground" />
          <span>Connection Specs</span>
        </h4>

        <dl className="divide-y divide-border/30 text-xs">
          {stats.mac_address && (
            <div className="flex items-center justify-between py-1.5">
              <dt className="text-muted-foreground">Device MAC</dt>
              <dd className="flex items-center gap-1 font-mono font-semibold text-foreground">
                <span>{stats.mac_address}</span>
                <button
                  type="button"
                  onClick={() => copyToClipboard(stats.mac_address!, "mac")}
                  className="text-muted-foreground hover:text-foreground p-1 rounded-none hover:bg-muted/40 transition-colors"
                  title="Copy MAC"
                >
                  {copiedKey === "mac" ? (
                    <CheckCircle2 className="size-3 text-emerald-500" />
                  ) : (
                    <Copy className="size-3" />
                  )}
                </button>
              </dd>
            </div>
          )}

          {stats.framed_ip && (
            <div className="flex items-center justify-between py-1.5">
              <dt className="text-muted-foreground">Assigned IP</dt>
              <dd className="font-mono font-semibold text-foreground">
                {stats.framed_ip}
              </dd>
            </div>
          )}

          {stats.radius_username && (
            <div className="flex items-center justify-between py-1.5">
              <dt className="text-muted-foreground">Session ID</dt>
              <dd className="flex items-center gap-1 font-mono font-semibold text-foreground">
                <span>{stats.radius_username}</span>
                <button
                  type="button"
                  onClick={() =>
                    copyToClipboard(stats.radius_username!, "user")
                  }
                  className="text-muted-foreground hover:text-foreground p-1 rounded-none hover:bg-muted/40 transition-colors"
                  title="Copy ID"
                >
                  {copiedKey === "user" ? (
                    <CheckCircle2 className="size-3 text-emerald-500" />
                  ) : (
                    <Copy className="size-3" />
                  )}
                </button>
              </dd>
            </div>
          )}

          {stats.site_name && (
            <div className="flex items-center justify-between py-1.5">
              <dt className="text-muted-foreground">Hotspot Location</dt>
              <dd className="font-semibold text-foreground">{stats.site_name}</dd>
            </div>
          )}
        </dl>
      </div>

      {/* 6. Primary Action: Extend Plan / Buy More Data */}
      {stats.can_extend_session !== false && (
        <div className="pt-1">
          <Link
            href={`/p/${slug}${mac ? `?mac=${encodeURIComponent(mac)}` : ""}`}
            className="flex h-12 w-full items-center justify-center gap-2 rounded-none bg-emerald-600 hover:bg-emerald-500 text-white text-sm font-semibold shadow-none transition-all active:scale-[0.98]"
          >
            <Sparkles className="size-4" />
            <span>Extend Plan or Buy More Data</span>
          </Link>
        </div>
      )}

      {/* Last updated timestamp */}
      {stats.usage_as_of && (
        <p className="text-center text-[10px] text-muted-foreground">
          Accounting updated: {new Date(stats.usage_as_of).toLocaleString()}
        </p>
      )}
      {lastUpdated && (
        <p className="text-center text-[10px] text-muted-foreground">
          Last updated: {lastUpdated.toLocaleTimeString()}
        </p>
      )}
    </div>
  );
}
