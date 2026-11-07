export const fieldClass =
  "mt-1 w-full rounded-md border border-input bg-card px-3 py-2 text-sm text-foreground outline-none ring-ring focus:ring-2";

export const primaryButton =
  "rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground disabled:opacity-60";

export const quietButton =
  "rounded-md border border-border bg-card px-3 py-2 text-sm disabled:opacity-60";

export const dangerButton =
  "rounded-md bg-destructive px-3 py-2 text-sm font-medium text-destructive-foreground disabled:opacity-60";

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString();
}

export function formatKobo(amount: number | null | undefined): string {
  if (amount == null) return "—";
  return `${amount.toLocaleString("en-NG")} kobo`;
}

export function message(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
