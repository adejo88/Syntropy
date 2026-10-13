const secretFields = new Set([
  "password",
  "password_hash",
  "pin",
  "pin_hash",
  "token",
  "access_token",
  "refresh_token",
  "authorization",
  "cookie",
  "cookies",
  "secret",
  "client_secret",
  "api_key",
  "private_key",
  "voucher_code",
  "voucher_codes",
  "code",
  "codes",
  "credentials",
]);

/** Preserve investigative hints and hashes, while hiding credential fields recursively. */
export function redactAuditMetadata(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(redactAuditMetadata);
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [
        key,
        secretFields.has(key.toLowerCase().replaceAll("-", "_"))
          ? "[redacted]"
          : redactAuditMetadata(item),
      ]),
    );
  }
  return value;
}

export function auditMetadata(log: {
  metadata?: Record<string, unknown> | null;
  details?: Record<string, unknown>;
}): Record<string, unknown> {
  const raw = log.metadata ?? log.details;
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
  return redactAuditMetadata(raw) as Record<string, unknown>;
}

export function formatAuditValue(value: unknown, key = ""): string {
  if (value === undefined) return "Not recorded";
  if (value === null) return "None";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number" && key.endsWith("_kobo")) {
    return new Intl.NumberFormat("en-NG", {
      style: "currency",
      currency: "NGN",
    }).format(value / 100);
  }
  if (
    typeof value === "number" &&
    (key.endsWith("_sec") || key.endsWith("_seconds"))
  )
    return `${value.toLocaleString()} seconds`;
  if (typeof value === "object") return JSON.stringify(value, null, 2);
  return String(value);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

export function auditChanges(metadata: Record<string, unknown>) {
  if (!isRecord(metadata.before) && !isRecord(metadata.after)) return [];
  const before = isRecord(metadata.before) ? metadata.before : {};
  const after = isRecord(metadata.after) ? metadata.after : {};
  return [...new Set([...Object.keys(before), ...Object.keys(after)])]
    .filter((key) => JSON.stringify(before[key]) !== JSON.stringify(after[key]))
    .map((key) => ({ key, before: before[key], after: after[key] }));
}

/** Normalize timezone without discarding the database's fractional-second precision. */
export function auditTimestampUTC(iso: string): string {
  const normalized = new Date(iso).toISOString();
  const fraction = iso.match(/\.(\d+)(?:Z|[+-]\d{2}:\d{2})$/)?.[1];
  return fraction
    ? normalized.replace(/\.\d{3}Z$/, `.${fraction}Z`)
    : normalized;
}
