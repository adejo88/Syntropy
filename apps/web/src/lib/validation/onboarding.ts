import { z } from "zod";

export const getStartedSchema = z.object({
  org_name: z.string().trim().min(2, "Organization name is required"),
  owner_name: z.string().trim().min(2, "Your name is required"),
  phone: z.string().trim().optional().or(z.literal("")),
  email: z.string().trim().toLowerCase().email("Enter a valid email"),
  password: z.string().min(10, "Password must be at least 10 characters"),
  country: z.enum(["NG", "UG", "KE", "GH"]),
  currency: z.string().min(3),
  first_site_name: z.string().trim().optional().or(z.literal("")),
  plan_code: z.string(),
});

export type GetStartedValues = z.infer<typeof getStartedSchema>;

/**
 * Tenant activation codes look like SYA-ABCDE-FGHIJ-KLMNP-QRSTU (Crockford
 * body, 4 groups of 5 after the prefix). Validation is intentionally loose —
 * length + charset — because the server, not the form, is the authority on
 * whether a code exists. Dashes/whitespace are allowed; the API normalizes.
 */
export const activationCodeSchema = z
  .string()
  .transform((v) => v.toUpperCase().replace(/[\s-]/g, ""))
  .refine((v) => v.length > 0, "Enter your activation code")
  .refine(
    (v) => v.startsWith("SYA") && v.length === 23,
    "Activation codes look like SYA-XXXXX-XXXXX-XXXXX-XXXXX",
  )
  .refine((v) => /^[0-9A-Z]+$/.test(v), "Codes use letters and digits only");

export type ActivationCodeValues = z.infer<typeof activationCodeSchema>;

export const adminSetupSchema = z
  .object({
    password: z.string().min(10, "Password must be at least 10 characters"),
    confirm: z.string().min(10, "Confirm your password"),
  })
  .refine((v) => v.password === v.confirm, {
    message: "Passwords do not match",
    path: ["confirm"],
  });

export type AdminSetupValues = z.infer<typeof adminSetupSchema>;
