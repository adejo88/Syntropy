import { z } from "zod";

export const inviteMemberSchema = z.object({
  email: z.string().trim().toLowerCase().email("Enter a valid email"),
  role: z.enum(["admin", "cashier", "viewer"]),
  password: z.string().min(10, "Password must be at least 10 characters"),
});

export type InviteMemberValues = z.infer<typeof inviteMemberSchema>;

export const gracePolicySchema = z.object({
  enabled: z.boolean(),
  max_duration_sec: z.number().int().min(0).max(86400),
  payment_intent_ttl_sec: z.number().int().min(60).max(172800),
  late_fulfill_days: z.number().int().min(0).max(30),
});

export type GracePolicyValues = z.infer<typeof gracePolicySchema>;

const optionalUrl = z
  .string()
  .optional()
  .or(z.literal(""))
  .refine((v) => !v || /^https?:\/\//.test(v), "Must be an http(s) URL");

export const brandingSchema = z.object({
  welcome_message: z.string().optional(),
  support_phone: z.string().optional(),
  support_whatsapp: z.string().optional(),
  facebook_url: optionalUrl,
  instagram_url: optionalUrl,
  x_url: optionalUrl,
  primary_color: z.string().optional(),
  logo_url: optionalUrl,
});

export type BrandingValues = z.infer<typeof brandingSchema>;

export const commsSchema = z.object({
  provider: z.string().min(1, "Provider is required"),
  sender_id: z.string().optional(),
  api_key: z.string().optional(),
});

export type CommsValues = z.infer<typeof commsSchema>;
