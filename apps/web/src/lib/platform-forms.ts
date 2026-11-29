import { z } from "zod";

export const createOrgSchema = z.object({
  name: z
    .string()
    .trim()
    .min(2, "Name must be at least 2 characters")
    .max(120, "Name must be at most 120 characters"),
  owner_email: z.string().trim().toLowerCase().email("Enter a valid email address"),
  owner_name: z
    .string()
    .trim()
    .max(120, "Name must be at most 120 characters")
    .optional()
    .or(z.literal("")),
  plan_id: z.string().uuid("Pick a plan"),
});

export type CreateOrgValues = z.infer<typeof createOrgSchema>;

export const grantAdminSchema = z.object({
  email: z.string().trim().toLowerCase().email("Enter a valid email address"),
  role: z.enum(["superadmin", "support"]),
});

export const lockReasonSchema = z
  .string()
  .trim()
  .min(3, "Give a reason of at least 3 characters")
  .max(500, "Reason must be at most 500 characters");

export const orgNameConfirmSchema = (expected: string) =>
  z.string().refine((value) => value === expected, {
    message: "Type the exact organization name to confirm",
  });

export const deleteConfirmSchema = z.object({
  name: z.string(),
  confirm: z.literal("delete", { message: 'Type "delete" to confirm' }),
});
