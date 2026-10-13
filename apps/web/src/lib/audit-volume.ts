export type AuditWindow = { from: string; to: string; hours: number };

type VolumeEvent = { created_at: string; outcome?: string };

/** UTC buckets are anchored to the requested window, including empty intervals. */
export function buildAuditBuckets(events: VolumeEvent[], window: AuditWindow) {
  const start = Date.parse(window.from);
  const end = Date.parse(window.to);
  const bucketMs = (window.hours <= 1 ? 5 / 60 : window.hours <= 24 ? 1 : window.hours <= 168 ? 6 : 24) * 3_600_000;
  const buckets = Array.from({ length: Math.ceil((end - start) / bucketMs) }, (_, index) => ({
    time: start + index * bucketMs,
    success: 0,
    denied: 0,
    failure: 0,
  }));
  for (const event of events) {
    const time = Date.parse(event.created_at);
    if (!Number.isFinite(time) || time < start || time > end) continue;
    const index = Math.min(Math.floor((time - start) / bucketMs), buckets.length - 1);
    const outcome = event.outcome || "success";
    if (buckets[index] && (outcome === "success" || outcome === "denied" || outcome === "failure")) {
      buckets[index][outcome] += 1;
    }
  }
  return buckets;
}
