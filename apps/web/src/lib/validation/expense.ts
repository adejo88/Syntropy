import { z } from "zod";

export const expenseSchema = z.object({
  category: z.string().trim().min(2, "Category is required"),
  title: z.string().trim().min(2, "Title is required"),
  amount_naira: z.coerce.number().positive("Amount must be greater than 0"),
  expense_date: z.string().min(1, "Date is required"),
  notes: z.string().optional(),
});

export type ExpenseValues = z.infer<typeof expenseSchema>;
