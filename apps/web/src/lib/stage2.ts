import { authFetch } from "@/lib/api";
export * from "@/lib/stage2-model";
import type { Stage2Spec, Stage2WizardView, Stage2Preview, Stage2ApplyResult, Stage2Issue } from "@/lib/stage2-model";

async function readError(res: Response): Promise<string> {
  const body = (await res.json().catch(() => ({}))) as {
    error?: { message?: string } | string;
    message?: string;
    issues?: Stage2Issue[];
  };
  const issues = body.issues?.filter((i) => i.severity === "error").map((i) => i.message);
  if (issues && issues.length) return issues.join("; ");
  if (typeof body.error === "object" && body.error?.message) return body.error.message;
  if (typeof body.error === "string") return body.error;
  if (body.message) return body.message;
  return `Request failed (${res.status})`;
}

export async function fetchStage2Wizard(
  token: string,
  routerId: string,
): Promise<Stage2WizardView> {
  const res = await authFetch(`/v1/routers/${routerId}/configuration`, token);
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as Stage2WizardView;
}

export async function saveStage2Spec(
  token: string,
  routerId: string,
  spec: Stage2Spec,
): Promise<Stage2WizardView> {
  const res = await authFetch(`/v1/routers/${routerId}/configuration`, token, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(spec),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as Stage2WizardView;
}

export async function previewStage2Spec(
  token: string,
  routerId: string,
  spec?: Stage2Spec,
): Promise<Stage2Preview> {
  const res = await authFetch(`/v1/routers/${routerId}/configuration/preview`, token, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(spec ? { spec } : {}),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as Stage2Preview;
}

export async function verifyStage2Guest(
  token: string,
  routerId: string,
  method: "android" | "ios" | "manual",
): Promise<void> {
  const res = await authFetch(`/v1/routers/${routerId}/configuration/guest-verification`, token, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ method }),
  });
  if (!res.ok) throw new Error(await readError(res));
}

export async function applyStage2Spec(
  token: string,
  routerId: string,
  opts: { spec?: Stage2Spec; confirmWanChange?: boolean } = {},
): Promise<Stage2ApplyResult> {
  const res = await authFetch(`/v1/routers/${routerId}/configuration/apply`, token, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      spec: opts.spec,
      confirm_wan_change: Boolean(opts.confirmWanChange),
    }),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as Stage2ApplyResult;
}

