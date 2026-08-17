import { z } from "zod";

export const paystackKeysSchema = z.object({
  public_key: z
    .string()
    .trim()
    .regex(
      /^pk_(test|live)_[A-Za-z0-9]+$/,
      "Public key must start with pk_test_ or pk_live_",
    ),
  secret: z
    .string()
    .trim()
    .regex(
      /^sk_(test|live)_[A-Za-z0-9]+$/,
      "Secret key must start with sk_test_ or sk_live_",
    ),
});

export type PaystackKeysValues = z.infer<typeof paystackKeysSchema>;

export function providerFieldsSchema(
  fields: { key: string; optional?: boolean }[],
) {
  const shape: Record<string, z.ZodTypeAny> = {};
  for (const f of fields) {
    shape[f.key] = f.optional
      ? z.string().optional()
      : z.string().trim().min(2, `${f.key} is required`);
  }
  return z.object(shape);
}
