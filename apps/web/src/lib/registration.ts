import { z } from "zod";

/**
 * "Register your company" form rules. The API (internal/registration) applies
 * the same rules; this copy only gives faster, friendlier feedback.
 * Kept free of Next imports so node --test can exercise it directly.
 */

export const NIGERIA_STATES = [
  "Abia", "Adamawa", "Akwa Ibom", "Anambra", "Bauchi", "Bayelsa", "Benue", "Borno",
  "Cross River", "Delta", "Ebonyi", "Edo", "Ekiti", "Enugu", "FCT - Abuja", "Gombe",
  "Imo", "Jigawa", "Kaduna", "Kano", "Katsina", "Kebbi", "Kogi", "Kwara", "Lagos",
  "Nasarawa", "Niger", "Ogun", "Ondo", "Osun", "Oyo", "Plateau", "Rivers", "Sokoto",
  "Taraba", "Yobe", "Zamfara",
] as const;

export const BUSINESS_TYPES = [
  { value: "hotel", label: "Hotel, guest house or short-let" },
  { value: "estate", label: "Residential estate or hostel" },
  { value: "school", label: "School or campus" },
  { value: "office", label: "Office or co-working space" },
  { value: "cafe_restaurant", label: "Café, restaurant or lounge" },
  { value: "event_venue", label: "Event centre or venue" },
  { value: "isp_reseller", label: "ISP or Wi-Fi reseller" },
  { value: "religious", label: "Church or mosque" },
  { value: "healthcare", label: "Hospital or clinic" },
  { value: "other", label: "Something else" },
] as const;

export const SITE_BUCKETS = [
  { value: "1", label: "1 location" },
  { value: "2-5", label: "2 to 5 locations" },
  { value: "6-20", label: "6 to 20 locations" },
  { value: "21+", label: "More than 20 locations" },
] as const;

export const ROUTER_BUCKETS = [
  { value: "1-2", label: "1 or 2 routers" },
  { value: "3-10", label: "3 to 10 routers" },
  { value: "11-50", label: "11 to 50 routers" },
  { value: "51+", label: "More than 50 routers" },
] as const;

export const HEARD_FROM = [
  { value: "referral", label: "A friend or another business" },
  { value: "search", label: "Search engine" },
  { value: "social", label: "Social media" },
  { value: "event", label: "Event or meetup" },
  { value: "existing_customer", label: "I use a Syntropy hotspot" },
  { value: "other", label: "Other" },
] as const;

const values = <T extends readonly { value: string }[]>(list: T) =>
  list.map((o) => o.value) as [T[number]["value"], ...T[number]["value"][]];

/**
 * Nigerian mobile number to E.164 (+234…), or "" when it is not one.
 * Accepts 0803 123 4567, 08031234567, +234 803 123 4567 and 2348031234567.
 */
export function normalizeNigerianPhone(raw: string): string {
  let s = raw.trim().replace(/[\s\-().]/g, "");
  if (s.startsWith("+234")) s = s.slice(4);
  else if (s.startsWith("234") && s.length === 13) s = s.slice(3);
  else if (s.startsWith("0") && s.length === 11) s = s.slice(1);
  else return "";
  return /^[789][01]\d{8}$/.test(s) ? `+234${s}` : "";
}

/** Shows +2348031234567 as +234 803 123 4567. */
export function formatNigerianPhone(e164: string): string {
  const m = /^\+234(\d{3})(\d{3})(\d{4})$/.exec(e164);
  return m ? `+234 ${m[1]} ${m[2]} ${m[3]}` : e164;
}

const noUrl = (label: string) => (v: string) => !/(https?:\/\/|www\.)/i.test(v) || `Enter ${label} without a web address`;

const line = (min: number, max: number, message: string) =>
  z
    .string()
    .transform((v) => v.replace(/\s+/g, " ").trim())
    .pipe(z.string().min(min, message).max(max, message));

export const companyStepSchema = z.object({
  company_name: line(2, 120, "Enter your company name (2 to 120 characters)").refine(
    (v) => noUrl("the company name")(v) === true,
    "Enter the company name without a web address",
  ),
  business_type: z.enum(values(BUSINESS_TYPES), { message: "Select the type of business" }),
  state: z.enum(NIGERIA_STATES, { message: "Select your state" }),
  city: line(2, 80, "Enter your city or town"),
  expected_sites: z.enum(values(SITE_BUCKETS), { message: "Select how many sites you expect" }),
  expected_routers: z.enum(values(ROUTER_BUCKETS), { message: "Select how many routers you expect" }),
});

export const contactStepSchema = z.object({
  contact_name: line(2, 100, "Enter your full name").refine(
    (v) => noUrl("your name")(v) === true,
    "Enter your name without a web address",
  ),
  email: z
    .string()
    .trim()
    .toLowerCase()
    .max(254, "Enter an email address in the correct format, like name@company.com")
    .email("Enter an email address in the correct format, like name@company.com"),
  phone: z
    .string()
    .refine((v) => normalizeNigerianPhone(v) !== "", {
      message: "Enter a Nigerian mobile number, like 0803 123 4567 or +234 803 123 4567",
    })
    .transform(normalizeNigerianPhone),
  heard_from: z.union([z.enum(values(HEARD_FROM)), z.literal("")]).optional(),
  notes: z.string().trim().max(1000, "Notes must be 1000 characters or fewer").optional(),
  consent: z.literal(true, { message: "Confirm that you agree to the privacy notice to continue" }),
  marketing_opt_in: z.boolean().optional(),
});

export const registrationSchema = companyStepSchema.extend(contactStepSchema.shape);

export type RegistrationValues = z.input<typeof registrationSchema>;

/** Field ids in form order, for the error summary and focus management. */
export const COMPANY_FIELDS = [
  "company_name",
  "business_type",
  "state",
  "city",
  "expected_sites",
  "expected_routers",
] as const;
export const CONTACT_FIELDS = [
  "contact_name",
  "email",
  "phone",
  "heard_from",
  "notes",
  "consent",
] as const;

export type FieldErrors = Partial<Record<string, string>>;

/** First message per field, in the order the issues came back. */
export function fieldErrors(issues: readonly { path: readonly PropertyKey[]; message: string }[]): FieldErrors {
  const out: FieldErrors = {};
  for (const issue of issues) {
    const key = String(issue.path[0] ?? "");
    if (key && !out[key]) out[key] = issue.message;
  }
  return out;
}

/** Orders errors to match the fields on screen. */
export function orderedErrors(errors: FieldErrors, order: readonly string[]): { field: string; message: string }[] {
  return order.filter((f) => errors[f]).map((f) => ({ field: f, message: errors[f]! }));
}

export type RegistrationConfig = {
  form_token: string;
  email_verification: boolean;
  turnstile_site_key: string;
  privacy_url: string;
  terms_url: string;
  consent_version: string;
};

export type SubmitOutcome =
  | { kind: "accepted"; next: "verify_email" | "review" }
  | { kind: "invalid"; fields: FieldErrors }
  | { kind: "expired" }
  | { kind: "challenge" }
  | { kind: "throttled" }
  | { kind: "error"; message: string };

/** Maps the API response to what the form shows. */
export function readSubmitResponse(status: number, body: unknown): SubmitOutcome {
  const b = (body ?? {}) as {
    next?: string;
    error?: { code?: string; message?: string; details?: { fields?: Record<string, string> } };
  };
  if (status === 202) return { kind: "accepted", next: b.next === "review" ? "review" : "verify_email" };
  const code = b.error?.code ?? "";
  if (status === 422 && b.error?.details?.fields) return { kind: "invalid", fields: { ...b.error.details.fields } };
  if (code === "REGISTRATION_FORM_EXPIRED") return { kind: "expired" };
  if (code === "REGISTRATION_CHALLENGE_FAILED") return { kind: "challenge" };
  if (status === 429) return { kind: "throttled" };
  return { kind: "error", message: b.error?.message || "We couldn't send your application. Try again shortly." };
}
