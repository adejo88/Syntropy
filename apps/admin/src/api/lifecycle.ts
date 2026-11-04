import { platformSend } from "./platform";

export type CreateOrgResult = {
  org_id: string;
  owner_user_id: string;
  delivery: "email" | "console_link";
  email_id?: string;
  // Present only when email is off. Shown once; never stored.
  invite_url?: string;
  expires_at: string;
};

const post = (path: string, body: unknown, method = "POST") =>
  platformSend(path, { method, body: JSON.stringify(body) });

export async function createOrg(input: {
  name: string;
  owner_email: string;
  owner_name?: string;
  plan_id: string;
}): Promise<CreateOrgResult> {
  return (await post("/v1/platform/orgs", input)) as CreateOrgResult;
}

export type OrgMember = {
  user_id: string;
  email: string;
  display_name: string | null;
  role: string;
  status: string;
  user_status: string;
};

export async function listOrgMembers(orgID: string): Promise<OrgMember[]> {
  const body = (await platformSend(`/v1/platform/orgs/${encodeURIComponent(orgID)}/members`)) as { members?: OrgMember[] };
  return body.members ?? [];
}

export async function renameOrg(orgID: string, name: string): Promise<void> {
  await post(`/v1/platform/orgs/${orgID}`, { name }, "PATCH");
}

export async function transferOwner(orgID: string, userID: string, confirmName: string): Promise<void> {
  await post(`/v1/platform/orgs/${orgID}/owner`, { user_id: userID, confirm_name: confirmName });
}

export async function extendTrial(orgID: string, days: number, reason: string): Promise<void> {
  await post(`/v1/platform/orgs/${orgID}/subscription/extend`, { days, reason });
}

export async function compOrg(orgID: string, reason: string): Promise<void> {
  await post(`/v1/platform/orgs/${orgID}/subscription/comp`, { reason });
}

// FR-54/55. Superadmin only.
export type ResetResult = { delivery: "email" | "console_link"; reset_url?: string; expires_at: string };
const user = (id: string) => `/v1/platform/users/${encodeURIComponent(id)}`;
export const lockUser = (id: string, reason: string) => post(`${user(id)}/lock`, { reason });
export const unlockUser = (id: string, reason: string) => post(`${user(id)}/unlock`, { reason });
export const revokeSessions = (id: string) => post(`${user(id)}/sessions/revoke`, {});
export const issueReset = async (id: string) => (await post(`${user(id)}/password-reset`, {})) as ResetResult;
