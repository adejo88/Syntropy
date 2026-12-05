export function usageIsKnown(freshness?: string, bytesUsed?: number): boolean {
  if (freshness) return freshness !== "unavailable";
  return typeof bytesUsed === "number";
}

export function sessionStateLabel(state?: string, online?: boolean): string {
  switch (state) {
    case "online":
      return "Online";
    case "accounting_delayed":
      return "Accounting delayed";
    case "plan_active":
      return "Plan active";
    case "unknown":
      return "Connection unknown";
    default:
      return online ? "Online" : "Plan active";
  }
}
