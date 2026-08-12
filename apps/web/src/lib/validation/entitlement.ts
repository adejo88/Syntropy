import { z } from "zod";

export const extendEntitlementSchema = z.object({
  extra_sec: z.coerce.number().int().positive("Extension must be greater than 0"),
});

export type ExtendEntitlementValues = z.infer<typeof extendEntitlementSchema>;
