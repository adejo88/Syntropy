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
