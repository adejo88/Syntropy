import { z } from "zod";

export const paystackKeysSchema = z.object({
  public_key: z.string().trim().min(8, "Public key is required"),
  secret: z.string().trim().min(8, "Secret key is required"),
});

export type PaystackKeysValues = z.infer<typeof paystackKeysSchema>;

export function providerFieldsSchema(
  fields: { key: string; optional?: boolean }[],
) {
  const shape: Record<string, z.ZodType<string>> = {};
  for (const f of fields) {
    shape[f.key] = f.optional
      ? z.string().optional().or(z.literal(""))
      : z.string().trim().min(2, `${f.key} is required`);
  }
  return z.object(shape);
}
