import { z } from "zod";

export const extendEntitlementSchema = z.object({
  extra_sec: z.coerce.number().int().positive("Extension must be greater than 0"),
});

export const extendHoursSchema = z.object({
  hours: z.coerce.number().positive("Enter a positive number of hours"),
});

export type ExtendEntitlementValues = z.infer<typeof extendEntitlementSchema>;
