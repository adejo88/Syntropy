function decodePayload(token: string): unknown {
  const part = token.split(".")[1];
  if (!part) return null;
  const base64 = part.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64 + "=".repeat((4 - (base64.length % 4)) % 4);
  const bytes = Uint8Array.from(atob(padded), (char) => char.charCodeAt(0));
  return JSON.parse(new TextDecoder().decode(bytes));
}

// plat is omitempty on the API. Absent and false are both not a system admin.
export function hasPlatClaim(token: string): boolean {
  try {
    const payload = decodePayload(token);
    if (!payload || typeof payload !== "object") return false;
    return (payload as { plat?: unknown }).plat === true;
  } catch {
    return false;
  }
}
