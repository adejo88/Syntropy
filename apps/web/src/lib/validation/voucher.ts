import { z } from "zod";

export const voucherFormatSchema = z.object({
  length: z.coerce.number().int().min(6).max(16).default(10),
  charset: z.enum(["crockford", "alphanumeric", "letters", "digits"]).default("crockford"),
  casing: z.enum(["upper", "lower"]).default("upper"),
  prefix: z
    .string()
    .regex(/^[A-Za-z0-9]{0,6}$/, "Prefix: up to 6 letters or digits")
    .optional()
    .or(z.literal("")),
  group: z.boolean().default(true),
});

export const issueVoucherBatchSchema = z.object({
  package_id: z.string().min(1, "Select a package"),
  quantity: z.coerce.number().int().min(1).max(500, "Max 500 per batch"),
  format: voucherFormatSchema.optional(),
});

export const specialVoucherSchema = z.object({
  package_id: z.string().min(1, "Select a package"),
  code: z
    .string()
    .trim()
    .min(4, "Code must be at least 4 characters")
    .max(24, "Code must be at most 24 characters")
    .regex(/^[A-Za-z0-9-]+$/, "Letters, digits, and dashes only"),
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
