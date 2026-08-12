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
});

export type GetStartedValues = z.infer<typeof getStartedSchema>;
