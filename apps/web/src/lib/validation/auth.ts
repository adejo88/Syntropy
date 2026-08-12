import { z } from "zod";

export const loginSchema = z.object({
  email: z.string().trim().toLowerCase().email("Enter a valid email"),
  password: z.string().min(10, "Password must be at least 10 characters"),
});

export type LoginValues = z.infer<typeof loginSchema>;

export const agentLoginSchema = z.object({
  phone: z.string().trim().min(10, "Enter a valid phone number"),
  pin: z
    .string()
    .min(4, "PIN must be at least 4 digits")
    .regex(/^\d+$/, "PIN must be numeric"),
});

export type AgentLoginValues = z.infer<typeof agentLoginSchema>;
