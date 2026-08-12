import { z } from "zod";

export const createAgentSchema = z.object({
  name: z.string().trim().min(2, "Agent name is required"),
  phone: z.string().trim().min(10, "Enter a valid phone"),
  commission_rate: z.coerce.number().min(0).max(100, "Commission is 0–100"),
});

export type CreateAgentValues = z.infer<typeof createAgentSchema>;

export const agentTopupSchema = z.object({
  amount_naira: z.coerce.number().positive("Amount must be greater than 0"),
});

export type AgentTopupValues = z.infer<typeof agentTopupSchema>;
