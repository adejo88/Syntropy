/** Flat Settings rail order. Keep in sync with SETTINGS_TABS. */
export const SETTINGS_TAB_IDS = [
  "general",
  "billing",
  "team",
  "account",
  "payments",
  "grace",
  "portal",
  "notifications",
] as const;

export type SettingsTabId = (typeof SETTINGS_TAB_IDS)[number];

export function settingsHref(
  pathname: string,
  query: string,
  tab: string,
): string {
  const params = new URLSearchParams(query);
  params.set("tab", tab);
  return `${pathname}?${params.toString()}`;
}

export function paymentEnvironment(
  provider: string,
  publicKey: string,
  selected: string,
): "test" | "live" {
  if (provider === "paystack")
    return publicKey.startsWith("pk_live_") ? "live" : "test";
  if (provider === "monnify")
    return publicKey.startsWith("MK_PROD_") ? "live" : "test";
  return selected === "live" ? "live" : "test";
}

/** Keep stored seconds exact when a policy isn't a whole number of minutes. */
export function durationInput(seconds: number): {
  value: number;
  unit: "seconds" | "minutes";
} {
  return seconds % 60 === 0
    ? { value: seconds / 60, unit: "minutes" }
    : { value: seconds, unit: "seconds" };
}

export function durationSeconds(
  value: number,
  unit: "seconds" | "minutes",
): number {
  return unit === "minutes" ? value * 60 : value;
}
