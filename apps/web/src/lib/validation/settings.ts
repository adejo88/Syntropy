import { z } from "zod";

export const inviteMemberSchema = z.object({
  email: z.string().trim().toLowerCase().email("Enter a valid email"),
  role: z.enum(["admin", "cashier", "viewer"]),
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
  primary_color: z
    .string()
    .regex(/^$|^#[0-9a-f]{6}$/i, "Use a six-digit hex color, such as #00B8A9")
    .nullable()
    .optional(),
  accent_color: z
    .string()
    .regex(/^$|^#[0-9a-f]{6}$/i, "Use a six-digit hex color, such as #00B8A9")
    .nullable()
    .optional(),
  secondary_color: z
    .string()
    .regex(/^$|^#[0-9a-f]{6}$/i, "Use a six-digit hex color, such as #00B8A9")
    .nullable()
    .optional(),
  theme_preset: z.string().nullable().optional(),
  welcome_message: z.string().nullable().optional(),
  tagline: z.string().nullable().optional(),
  announcement_banner: z.string().nullable().optional(),
  default_tab: z.enum(["plans", "voucher"]).nullable().optional(),
  support_phone: z.string().nullable().optional(),
  support_whatsapp: z.string().nullable().optional(),
  location_note: z.string().nullable().optional(),
  facebook_url: optionalUrl,
  instagram_url: optionalUrl,
  tiktok_url: optionalUrl,
  x_url: optionalUrl,
  website_url: optionalUrl,
  terms_url: optionalUrl,
  custom_terms_text: z.string().nullable().optional(),
  show_ndpa_badge: z.boolean().nullable().optional(),
  show_logo: z.boolean().nullable().optional(),
  enable_online_payment: z.boolean().nullable().optional(),
});

export type BrandingValues = z.infer<typeof brandingSchema>;

export const commsSchema = z.object({
  provider: z.string().min(1, "Provider is required"),
  sender_id: z.string().optional(),
  api_key: z.string().optional(),
});

export type CommsValues = z.infer<typeof commsSchema>;

export const profileSchema = z.object({
  display_name: z
    .string()
    .trim()
    .max(120, "Name must be 120 characters or fewer"),
  email: z.string().trim().toLowerCase().email("Enter a valid email"),
  current_password: z.string().optional(),
});

export type ProfileValues = z.infer<typeof profileSchema>;

export const changePasswordSchema = z
  .object({
    current_password: z.string().min(1, "Enter your current password"),
    new_password: z.string().min(10, "Password must be at least 10 characters"),
    confirm: z.string(),
  })
  .refine((v) => v.new_password === v.confirm, {
    message: "Passwords do not match",
    path: ["confirm"],
  });

export type ChangePasswordValues = z.infer<typeof changePasswordSchema>;

export const transferOwnershipSchema = z.object({
  confirm_name: z.string().trim().min(1, "Type the organization name to confirm"),
});
