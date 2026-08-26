"use client";

import { useEffect, useState, useMemo } from "react";
import Link from "next/link";
import {
  Activity,
  AlertCircle,
  ArrowDownCircle,
  ArrowUpCircle,
  CheckCircle2,
  Clock,
  Copy,
  ExternalLink,
  Gauge,
  HardDrive,
  Info,
  Loader2,
  RefreshCw,
  RotateCcw,
  ShieldAlert,
  Smartphone,
  Sparkles,
  Ticket,
  Wifi,
  Zap,
} from "lucide-react";
import {
  formatBytes,
  formatDurationDetailed,
  formatTimeComponents,
  type SessionStats,
} from "@/lib/api";
import { cn } from "@/lib/utils";

export type SessionStatsCardProps = {
  stats: SessionStats | null;
  slug: string;
  accent?: string;
  loading?: boolean;
  onRefresh?: () => void;
  lastUpdated?: Date | null;
  mac?: string;
};

export function SessionStatsCard({
  stats,
  slug,
  accent = "#00B8A9",
  loading = false,
  onRefresh,
  lastUpdated,
  mac,
}: SessionStatsCardProps) {
  // Local second-by-second ticker between API polls
  const [countdown, setCountdown] = useState<number | null>(
    stats?.seconds_remaining ?? null,
  );
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  useEffect(() => {
    setCountdown(stats?.seconds_remaining ?? null);
  }, [stats?.seconds_remaining]);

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

  if (!stats) {
    return (
      <div className="space-y-4">
        <div className="h-64 animate-pulse rounded-3xl border border-slate-200/80 bg-white/90 p-6 shadow-sm" />
        <div className="h-40 animate-pulse rounded-3xl border border-slate-200/80 bg-white/90 p-6 shadow-sm" />
      </div>
    );
  }

  const isConnected = stats.connected;
  const isGrace = stats.status === "grace";
  const isExpired = countdown === 0 || (!isConnected && !loading);
  const isUnlimitedData = stats.bytes_limit == null;

  // Data Calculations
  const bytesUsed = stats.bytes_used || 0;
  const bytesLimit = stats.bytes_limit || 0;
  const bytesRemaining =
    stats.bytes_remaining ??
    (isUnlimitedData ? null : Math.max(0, bytesLimit - bytesUsed));
  const dataPercent =
    isUnlimitedData || bytesLimit <= 0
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
  const rateLimitParts = useMemo(() => {
    if (!stats.rate_limit) return null;
    const parts = stats.rate_limit.split("/");
    if (parts.length >= 2) {
      return {
        up: parts[0].trim(),
        down: parts[1].split(" ")[0].trim(),
      };
    }
    return { up: stats.rate_limit, down: stats.rate_limit };
  }, [stats.rate_limit]);

  if (!isConnected) {
    return (
      <div className="overflow-hidden rounded-3xl border border-slate-200/80 bg-white p-6 shadow-sm text-center space-y-4">
        <div className="mx-auto flex size-16 items-center justify-center rounded-2xl bg-amber-500/10 text-amber-600">
          <ShieldAlert className="size-8" />
        </div>
        <div className="space-y-1">
          <h3 className="text-base font-extrabold text-slate-900">
            No Active Internet Session
          </h3>
          <p className="text-xs text-slate-500 max-w-sm mx-auto">
            This device does not currently have an active Wi‑Fi plan or your
            previous session has expired.
          </p>
        </div>

        <div className="pt-2 flex flex-col sm:flex-row gap-2.5 justify-center">
          <Link
            href={`/p/${slug}${mac ? `?mac=${encodeURIComponent(mac)}` : ""}`}
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl px-5 text-xs font-bold text-white shadow-xs transition-all active:scale-[0.98]"
            style={{ backgroundColor: accent }}
          >
            <Zap className="size-3.5" />
            <span>Choose an Internet Plan</span>
          </Link>
          <Link
            href={`/p/${slug}?tab=voucher${mac ? `&mac=${encodeURIComponent(mac)}` : ""}`}
            className="inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-slate-200 bg-slate-50/70 px-4 text-xs font-bold text-slate-700 hover:bg-slate-100 transition-all"
          >
            <Ticket className="size-3.5" />
            <span>Redeem Voucher</span>
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {/* 1. Header Status & Quick Actions Bar */}
      <div className="flex items-center justify-between gap-3 px-1">
        <div className="flex items-center gap-2">
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-bold shadow-2xs",
              isGrace
                ? "bg-amber-500/10 text-amber-700 border border-amber-500/20"
                : stats.online
                  ? "bg-emerald-500/10 text-emerald-700 border border-emerald-500/20"
                  : "bg-teal-500/10 text-teal-700 border border-teal-500/20",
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
                : stats.online
                  ? "Live Connected"
                  : "Active Plan"}
            </span>
          </span>

          {stats.fup_active && (
            <span className="inline-flex items-center gap-1 rounded-full bg-orange-500/10 border border-orange-500/20 px-2.5 py-0.5 text-[11px] font-bold text-orange-700">
              <Activity className="size-3" />
              <span>FUP Throttled</span>
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          {onRefresh && (
            <button
              type="button"
              onClick={onRefresh}
              disabled={loading}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 text-[11px] font-bold text-slate-600 shadow-2xs hover:bg-slate-50 transition-all active:scale-95 disabled:opacity-50"
              title="Refresh live counters"
            >
              <RefreshCw
                className={cn("size-3", loading && "animate-spin text-teal-600")}
              />
              <span className="hidden sm:inline">Refresh</span>
            </button>
          )}
        </div>
      </div>

      {/* 2. Hero Card: Time Remaining & Circular Visual Gauge */}
      <div className="relative overflow-hidden rounded-3xl border border-slate-200/80 bg-white p-5 sm:p-6 shadow-sm">
        {/* Subtle Ambient Background Gradient */}
        <div
          className="pointer-events-none absolute -right-12 -top-12 size-48 rounded-full opacity-10 blur-2xl"
          style={{ backgroundColor: accent }}
        />

        <div className="flex flex-col items-center sm:flex-row sm:items-center sm:justify-between gap-5">
          {/* Left Column: Plan Title & Time Breakdown */}
          <div className="text-center sm:text-left space-y-1.5">
            <div className="inline-flex items-center gap-1.5 text-[11px] font-black uppercase tracking-wider text-slate-400">
              <Clock className="size-3.5" />
              <span>Time Remaining</span>
            </div>

            <div className="flex items-baseline justify-center sm:justify-start gap-1 font-mono">
              {timeComp.days > 0 && (
                <div className="flex items-baseline gap-0.5">
                  <span className="text-3xl sm:text-4xl font-black text-slate-900">
                    {timeComp.days}
                  </span>
                  <span className="text-xs font-bold text-slate-400 mr-2">
                    d
                  </span>
                </div>
              )}
              <div className="flex items-baseline gap-0.5">
                <span className="text-3xl sm:text-4xl font-black text-slate-900">
                  {String(timeComp.hours).padStart(2, "0")}
                </span>
                <span className="text-xs font-bold text-slate-400 mr-1.5">
                  h
                </span>
              </div>
              <span className="text-2xl font-bold text-slate-300">:</span>
              <div className="flex items-baseline gap-0.5">
                <span className="text-3xl sm:text-4xl font-black text-slate-900">
                  {String(timeComp.minutes).padStart(2, "0")}
                </span>
                <span className="text-xs font-bold text-slate-400 mr-1.5">
                  m
                </span>
              </div>
              <span className="text-2xl font-bold text-slate-300">:</span>
              <div className="flex items-baseline gap-0.5">
                <span
                  className="text-3xl sm:text-4xl font-black"
                  style={{ color: accent }}
                >
                  {String(timeComp.seconds).padStart(2, "0")}
                </span>
                <span className="text-xs font-bold text-slate-400">s</span>
              </div>
            </div>

            <p className="text-xs font-semibold text-slate-500">
              Plan:{" "}
              <strong className="text-slate-800">
                {stats.plan_name || "High-Speed Access"}
              </strong>
            </p>
          </div>

          {/* Right Column: Circular Progress Ring Indicator */}
          <div className="relative flex size-24 shrink-0 items-center justify-center">
            <svg className="size-full -rotate-90" viewBox="0 0 36 36">
              {/* Background Ring */}
              <path
                className="text-slate-100"
                strokeWidth="3.5"
                stroke="currentColor"
                fill="none"
                d="M18 2.0845 a 15.9155 15.9155 0 0 1 0 31.831 a 15.9155 15.9155 0 0 1 0 -31.831"
              />
              {/* Foreground Animated Ring */}
              <path
                strokeDasharray={`${timePercent}, 100`}
                strokeWidth="3.5"
                strokeLinecap="round"
                stroke={accent}
                fill="none"
                className="transition-all duration-1000 ease-out"
                d="M18 2.0845 a 15.9155 15.9155 0 0 1 0 31.831 a 15.9155 15.9155 0 0 1 0 -31.831"
              />
            </svg>
            <div className="absolute flex flex-col items-center justify-center text-center">
              <span className="text-xs font-black text-slate-800">
                {Math.round(timePercent)}%
              </span>
              <span className="text-[9px] font-bold text-slate-400 uppercase">
                Valid
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* 3. Data Usage & Quota Bar Card */}
      <div className="rounded-3xl border border-slate-200/80 bg-white p-5 shadow-sm space-y-3.5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <HardDrive className="size-4" style={{ color: accent }} />
            <h4 className="text-xs font-bold uppercase tracking-wider text-slate-700">
              Data Allowance
            </h4>
          </div>
          <span className="text-xs font-black text-slate-900">
            {isUnlimitedData
              ? "Unlimited Data Plan"
              : `${formatBytes(bytesUsed)} of ${formatBytes(bytesLimit)}`}
          </span>
        </div>

        {/* Linear Progress Bar */}
        <div className="relative h-3.5 w-full overflow-hidden rounded-full bg-slate-100 p-0.5">
          <div
            className={cn(
              "h-full rounded-full transition-all duration-500 ease-out",
              dataPercent > 90
                ? "bg-red-500"
                : dataPercent > 75
                  ? "bg-amber-500"
                  : "bg-teal-500",
            )}
            style={{
              width: isUnlimitedData ? "100%" : `${Math.max(4, dataPercent)}%`,
              backgroundColor: isUnlimitedData ? accent : undefined,
            }}
          />
        </div>

        {/* Data Meta Stats */}
        <div className="flex items-center justify-between text-xs text-slate-500 pt-0.5">
          <span>Used: {formatBytes(bytesUsed)}</span>
          <span>
            {isUnlimitedData
              ? "No quota limit"
              : `Remaining: ${formatBytes(bytesRemaining)}`}
          </span>
        </div>
      </div>

      {/* 4. Live Bandwidth & Real-Time Throughput Card */}
      <div className="rounded-3xl border border-slate-200/80 bg-white p-5 shadow-sm space-y-3.5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Gauge className="size-4 text-indigo-600" />
            <h4 className="text-xs font-bold uppercase tracking-wider text-slate-700">
              Live Network Metrics
            </h4>
          </div>
          <span className="inline-flex items-center gap-1 text-[11px] font-bold text-slate-400">
            <Zap className="size-3 text-amber-500" />
            {rateLimitParts ? `${rateLimitParts.down} Max` : "Burstable"}
          </span>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
          {/* Download Octets */}
          <div className="rounded-2xl border border-slate-100 bg-slate-50/70 p-3 text-left">
            <div className="flex items-center gap-1 text-slate-400 text-[10px] font-bold uppercase">
              <ArrowDownCircle className="size-3 text-emerald-600" />
              <span>Downloaded</span>
            </div>
            <p className="mt-1 text-sm font-black text-slate-900">
              {formatBytes(stats.output_octets ?? bytesUsed)}
            </p>
          </div>

          {/* Upload Octets */}
          <div className="rounded-2xl border border-slate-100 bg-slate-50/70 p-3 text-left">
            <div className="flex items-center gap-1 text-slate-400 text-[10px] font-bold uppercase">
              <ArrowUpCircle className="size-3 text-sky-600" />
              <span>Uploaded</span>
            </div>
            <p className="mt-1 text-sm font-black text-slate-900">
              {formatBytes(stats.input_octets ?? 0)}
            </p>
          </div>

          {/* Speed Tier Profile */}
          <div className="col-span-2 sm:col-span-1 rounded-2xl border border-slate-100 bg-slate-50/70 p-3 text-left">
            <div className="flex items-center gap-1 text-slate-400 text-[10px] font-bold uppercase">
              <Activity className="size-3 text-indigo-600" />
              <span>Speed Tier</span>
            </div>
            <p className="mt-1 text-sm font-black text-slate-900 truncate">
              {stats.rate_limit || "Unrestricted"}
            </p>
          </div>
        </div>
      </div>

      {/* 5. Device & Session Identification Card */}
      <div className="rounded-3xl border border-slate-200/80 bg-white p-5 shadow-sm space-y-3">
        <h4 className="text-xs font-bold uppercase tracking-wider text-slate-700 flex items-center gap-1.5">
          <Smartphone className="size-3.5 text-slate-400" />
          <span>Device & Connection Details</span>
        </h4>

        <dl className="divide-y divide-slate-100 text-xs">
          {stats.mac_address && (
            <div className="flex items-center justify-between py-2">
              <dt className="text-slate-500 font-medium">Device MAC</dt>
              <dd className="flex items-center gap-1.5 font-mono font-bold text-slate-800">
                <span>{stats.mac_address}</span>
                <button
                  type="button"
                  onClick={() => copyToClipboard(stats.mac_address!, "mac")}
                  className="text-slate-400 hover:text-slate-600 p-0.5"
                  title="Copy MAC"
                >
                  {copiedKey === "mac" ? (
                    <CheckCircle2 className="size-3.5 text-emerald-600" />
                  ) : (
                    <Copy className="size-3.5" />
                  )}
                </button>
              </dd>
            </div>
          )}

          {stats.framed_ip && (
            <div className="flex items-center justify-between py-2">
              <dt className="text-slate-500 font-medium">Assigned IP</dt>
              <dd className="font-mono font-bold text-slate-800">
                {stats.framed_ip}
              </dd>
            </div>
          )}

          {stats.radius_username && (
            <div className="flex items-center justify-between py-2">
              <dt className="text-slate-500 font-medium">Session ID</dt>
              <dd className="flex items-center gap-1.5 font-mono font-bold text-slate-800">
                <span>{stats.radius_username}</span>
                <button
                  type="button"
                  onClick={() =>
                    copyToClipboard(stats.radius_username!, "user")
                  }
                  className="text-slate-400 hover:text-slate-600 p-0.5"
                  title="Copy ID"
                >
                  {copiedKey === "user" ? (
                    <CheckCircle2 className="size-3.5 text-emerald-600" />
                  ) : (
                    <Copy className="size-3.5" />
                  )}
                </button>
              </dd>
            </div>
          )}

          {stats.site_name && (
            <div className="flex items-center justify-between py-2">
              <dt className="text-slate-500 font-medium">Hotspot Location</dt>
              <dd className="font-bold text-slate-800">{stats.site_name}</dd>
            </div>
          )}
        </dl>
      </div>

      {/* 6. Primary Action Button: Extend Plan / Buy More Data */}
      {stats.can_extend_session !== false && (
        <div className="pt-1">
          <Link
            href={`/p/${slug}${mac ? `?mac=${encodeURIComponent(mac)}` : ""}`}
            className="flex h-12 w-full items-center justify-center gap-2 rounded-2xl text-xs sm:text-sm font-bold text-white shadow-xs transition-all active:scale-[0.98]"
            style={{ backgroundColor: accent }}
          >
            <Sparkles className="size-4" />
            <span>Extend Plan or Buy More Data</span>
          </Link>
        </div>
      )}

      {/* Last updated timestamp */}
      {lastUpdated && (
        <p className="text-center text-[10px] text-slate-400">
          Last updated: {lastUpdated.toLocaleTimeString()}
        </p>
      )}
    </div>
  );
}
