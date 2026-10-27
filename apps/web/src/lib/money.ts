/** Parse decimal naira without multiplying a floating-point amount. */
export function nairaToKobo(input: string): number {
  const value = input.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(value))
    throw new Error("Enter a positive amount with at most two decimal places.");
  const [whole, fraction = ""] = value.split(".");
  const kobo = BigInt(whole) * BigInt(100) + BigInt(fraction.padEnd(2, "0"));
  if (kobo <= BigInt(0) || kobo > BigInt(9_000_000_000_000))
    throw new Error(
      "Amount must be greater than zero and no more than ₦90 billion.",
    );
  return Number(kobo);
}
/** Retain a request identity across network retries; edits create a new identity. */
export function financialRequestKey(
  previous: { payload: string; key: string } | null,
  payload: string,
) {
  return previous?.payload === payload
    ? previous
    : { payload, key: crypto.randomUUID() };
}
