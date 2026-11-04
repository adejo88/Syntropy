// FR-40: usage against a cap. "at" when used reaches the cap, "over" when an
// override lowered the cap below existing usage. Pure for node tests.
export type LimitState = "none" | "ok" | "at" | "over";

export function limitState(used: number, max: number | null): LimitState {
  if (max == null) return "none";
  if (used > max) return "over";
  if (used === max) return "at";
  return "ok";
}
