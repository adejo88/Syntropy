import { z } from "zod";

export const voucherFormatSchema = z
  .object({
    length: z.coerce.number().int().min(6).max(16).default(10),
    charset: z.enum(["crockford", "alphanumeric", "letters", "digits"]).default("crockford"),
    casing: z.enum(["upper", "lower"]).default("upper"),
    prefix: z
      .string()
      .regex(/^[A-Za-z0-9]{0,6}$/, "Prefix: up to 6 letters or digits")
      .optional()
      .or(z.literal("")),
    group: z.boolean().default(true),
  })
  // NIST SP 800-63B §5.1.2.1 gives look-up secrets a 20-bit floor. Ten digits at
  // six characters is 19.9 bits, and the server silently raises it; refuse the
  // combination here so the printed length matches what the operator picked.
  .refine((f) => f.charset !== "digits" || f.length >= 7, {
    message: "Digits-only codes need at least 7 characters",
    path: ["length"],
  });

export const issueVoucherBatchSchema = z.object({
  package_id: z.string().min(1, "Select a package"),
  quantity: z.coerce.number().int().min(1).max(500, "Max 500 per batch"),
  max_redemptions: z.coerce.number().int().min(1).max(10000).default(1),
  format: voucherFormatSchema.optional(),
});

export const specialVoucherSchema = z.object({
  package_id: z.string().min(1, "Select a package"),
  code: z
    .string()
    .trim()
    .max(24, "Code must be at most 24 characters")
    .regex(/^[A-Za-z0-9-]+$/, "Letters, digits, and dashes only")
    // The server strips separators before hashing, so the length that decides
    // whether the code is guessable is the alphanumeric count, not what was
    // typed. 8 is the AAA-05 floor: a vanity code is chosen by a person, not
    // drawn from an alphabet, so eight characters is what keeps even an
    // all-digit code above NIST's 20-bit minimum for look-up secrets.
    .refine((v) => v.replace(/[^A-Za-z0-9]/g, "").length >= 8, {
      message: "Code must have at least 8 letters or digits",
    }),
  max_redemptions: z.coerce.number().int().min(1).max(10000).default(1),
  note: z.string().max(200).optional(),
});

export type IssueVoucherBatchValues = z.infer<typeof issueVoucherBatchSchema>;

export const restoreTokenSchema = z.object({
  token: z.string().trim().min(8, "Paste your restore code"),
});

export type RestoreTokenValues = z.infer<typeof restoreTokenSchema>;

export const redeemVoucherSchema = z.object({
  code: z
    .string()
    .trim()
    .transform((s) => s.replace(/[\s-]+/g, "").toUpperCase())
    .pipe(z.string().min(4, "Enter your voucher code")),
});

export type RedeemVoucherValues = z.infer<typeof redeemVoucherSchema>;
