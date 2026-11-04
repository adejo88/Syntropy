import { platformSend } from "./platform";

export type MFAStatus = { enabled: boolean; pending: boolean };
export type MFAEnrollment = { secret: string; otpauth_uri: string };

export const getMFA = () => platformSend("/platform/mfa") as Promise<MFAStatus>;
export const enrollMFA = () => platformSend("/platform/mfa/enroll", { method: "POST", body: "{}" }) as Promise<MFAEnrollment>;
export const confirmMFA = (code: string) =>
  platformSend("/platform/mfa/confirm", { method: "POST", body: JSON.stringify({ code }) });
export const disableMFA = (code: string) =>
  platformSend("/platform/mfa/disable", { method: "POST", body: JSON.stringify({ code }) });
