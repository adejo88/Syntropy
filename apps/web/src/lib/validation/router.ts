import { z } from "zod";

export const routerSchema = z.object({
  siteId: z.string().min(1, "Please select a site"),
  name: z.string().min(2, "Router name must be at least 2 characters"),
  portalSlug: z
    .string()
    .min(2, "Portal slug must be at least 2 characters")
    .regex(
      /^[a-z0-9-]+$/,
      "Slug must contain only lowercase letters, numbers, and hyphens",
    ),
  enforcementMode: z.enum(["radius", "socket"]),
  hotspotLoginUrl: z
    .string()
    .url("Must be a valid HTTP URL")
    .default("http://10.10.0.1/login"),
});

export type RouterValues = z.infer<typeof routerSchema>;

export const routerDetailsSchema = z.object({
  name: z.string().min(2, "Router name must be at least 2 characters"),
  portalSlug: z
    .string()
    .min(2, "Portal slug must be at least 2 characters")
    .regex(
      /^[a-z0-9-]+$/,
      "Slug must contain only lowercase letters, numbers, and hyphens",
    ),
  enforcementMode: z.enum(["radius", "socket"]),
  hotspotDns: z.string().optional(),
  location: z.string().optional(),
  description: z.string().optional(),
  wanInterface: z
    .string()
    .min(1, "WAN interface is required")
    .regex(/^[A-Za-z0-9._-]+$/, "Invalid interface name"),
  hotspotLoginUrl: z.string().url("Must be a valid HTTP URL").optional(),
});

export type RouterDetailsValues = z.infer<typeof routerDetailsSchema>;

// Config-push job lifecycle (honest outcomes from the WG op push).
export const configJobStatusSchema = z.enum([
  "running",
  "succeeded",
  "failed",
  "pending_zero_touch",
]);

export const applyReportItemSchema = z.object({
  code: z.string(),
  message: z.string(),
  ok: z.boolean(),
});

export const rosOpResultSchema = z.object({
  index: z.number().int(),
  menu: z.string().optional(),
  action: z.string().optional(),
  ok: z.boolean(),
  error: z.string().optional(),
  note: z.string().optional(),
});

export const configJobSchema = z.object({
  id: z.string().min(1),
  router_id: z.string().min(1),
  status: configJobStatusSchema.or(z.string()),
  result_report: z.array(applyReportItemSchema).optional(),
  error_message: z.string().nullable().optional(),
  apply_rsc: z.string().optional(),
  zero_touch: z
    .object({
      command: z.string(),
      fetch_only: z.string().optional(),
      url: z.string(),
      expires_at: z.string().optional(),
    })
    .nullable()
    .optional(),
  created_at: z.string(),
  finished_at: z.string().nullable().optional(),
});

export type ConfigJobValues = z.infer<typeof configJobSchema>;

export type RosOpResult = z.infer<typeof rosOpResultSchema>;

// Response shape for one-off pushes (metrics/tether/reboot with ?apply=true).
export const oneOffApplyResponseSchema = z.object({
  router_id: z.string(),
  rsc: z.string(),
  applied: z.boolean().optional(),
  attempted: z.boolean().optional(),
  reason: z.string().optional(),
  report: z.array(rosOpResultSchema).optional(),
  guidance: z.array(z.string()).optional(),
});

export type OneOffApplyResponse = z.infer<typeof oneOffApplyResponseSchema>;
