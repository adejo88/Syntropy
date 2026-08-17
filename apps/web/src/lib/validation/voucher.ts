import { z } from "zod";

export const issueVoucherBatchSchema = z.object({
  package_id: z.string().min(1, "Select a package"),
  quantity: z.coerce.number().int().min(1).max(500, "Max 500 per batch"),
});

export type IssueVoucherBatchValues = z.infer<typeof issueVoucherBatchSchema>;

export const redeemVoucherSchema = z.object({
  code: z
    .string()
    .trim()
    .transform((s) => s.replace(/[\s-]+/g, "").toUpperCase())
    .pipe(z.string().min(4, "Enter your voucher code")),
});

export type RedeemVoucherValues = z.infer<typeof redeemVoucherSchema>;
