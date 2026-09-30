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
  .nullable()
  .optional()
  .or(z.literal(""))
  .refine(
    (v) =>
      !v ||
      /^https?:\/\//i.test(v) ||
      /^[a-zA-Z0-9-]+\.[a-zA-Z]{2,}/i.test(v) ||
      /^\/v1\/public\/sites\/[0-9a-f-]+\/media\/(logo|banner|background)$/i.test(
        v,
      ),
    "Must be an http(s) URL or uploaded media path",
  );

export const brandingSchema = z.object({
  logo_url: optionalUrl,
  banner_url: optionalUrl,
  background_url: optionalUrl,
  primary_color: z.string().optional(),
  accent_color: z.string().optional(),
  secondary_color: z.string().optional(),
  theme_preset: z.string().optional(),
  welcome_message: z.string().optional(),
  tagline: z.string().optional(),
  announcement_banner: z.string().optional(),
  amenities: z.array(z.string()).optional(),
  default_tab: z.enum(["plans", "voucher"]).optional().or(z.string().optional()),
  support_phone: z.string().optional(),
  support_whatsapp: z.string().optional(),
  location_note: z.string().optional(),
  facebook_url: optionalUrl,
  instagram_url: optionalUrl,
  tiktok_url: optionalUrl,
  x_url: optionalUrl,
  website_url: optionalUrl,
  terms_url: optionalUrl,
  custom_terms_text: z.string().optional(),
  show_ndpa_badge: z.boolean().optional(),
  show_logo: z.boolean().optional(),
  enable_online_payment: z.boolean().optional(),
});

export type BrandingValues = z.infer<typeof brandingSchema>;

export const commsSchema = z.object({
  provider: z.string().min(1, "Provider is required"),
  sender_id: z.string().optional(),
  api_key: z.string().optional(),
});

export type CommsValues = z.infer<typeof commsSchema>;
