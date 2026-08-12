import { z } from "zod";

export const siteSchema = z.object({
  name: z.string().trim().min(2, "Site name must be at least 2 characters"),
  timezone: z.string().min(1, "Timezone is required"),
});

export type SiteValues = z.infer<typeof siteSchema>;
