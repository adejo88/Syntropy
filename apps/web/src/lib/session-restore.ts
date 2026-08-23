export function restoreStorageKey(slug: string): string {
  return `syntropy_restore_${slug}`;
}

export function readRestoreToken(slug: string): string | null {
  if (typeof window === "undefined") return null;
  try {
    const v = localStorage.getItem(restoreStorageKey(slug));
    return v && v.trim() ? v.trim() : null;
  } catch {
    return null;
  }
}

export function writeRestoreToken(slug: string, token: string): void {
  if (typeof window === "undefined" || !token.trim()) return;
  try {
    localStorage.setItem(restoreStorageKey(slug), token.trim());
  } catch {
    /* private mode */
  }
}

export function clearRestoreToken(slug: string): void {
  if (typeof window === "undefined") return;
  try {
    localStorage.removeItem(restoreStorageKey(slug));
  } catch {
    /* ignore */
  }
}

export function sessionErrorMessage(code?: string, fallback?: string): string {
  switch (code) {
    case "SESSION_EXPIRED":
      return "Your session ended. Buy a plan or redeem a new voucher.";
    case "VOUCHER_USED":
      return "This code is no longer valid.";
    case "VOUCHER_NOT_FOUND":
      return "Invalid code.";
    case "PROOF_INVALID":
      return "Could not restore that session.";
    case "RESTORE_INVALID":
      return "Restore code is invalid or expired.";
    default:
      return fallback || "Could not restore your session.";
  }
}

export function parseApiError(body: unknown, httpStatus: number): {
  code?: string;
  message: string;
} {
  const obj = body as { error?: { code?: string; message?: string }; message?: string };
  const code = obj?.error?.code;
  const raw = obj?.error?.message || obj?.message;
  return {
    code,
    message: sessionErrorMessage(code, raw || `request failed (${httpStatus})`),
  };
}
