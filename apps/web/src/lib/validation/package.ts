import { z } from "zod";

export const packageFormSchema = z.object({
  name: z.string().trim().min(2, "Package name is required"),
  service_type: z.enum(["hotspot", "pppoe"]),
  price_naira: z.number().min(50, "Minimum price is ₦50"),
  max_devices: z.number().int().min(1, "Min 1 device"),
  duration: z.number().positive("Duration is required"),
  duration_unit: z.enum(["Minute(s)", "Hour(s)", "Day(s)"]),
  download_mbps: z.number().positive("Download limit is required"),
  upload_mbps: z.number().positive("Upload limit is required"),
  byte_limit: z.string().optional(),
  byte_unit: z.enum(["KB", "MB", "GB"]),
  validity: z.string().optional(),
  validity_unit: z.enum(["Minute(s)", "Hour(s)", "Day(s)"]),
  notes: z.string().optional(),
  framed_pool: z.string().optional(),
});

export type PackageFormValues = z.infer<typeof packageFormSchema>;
