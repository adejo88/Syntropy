// accessTokenAfterSwitch keeps the working access token when a switch response
// does not include a replacement. An EdDSA session is often returned unchanged,
// and an omitted token must not clear the one already stored.
export function accessTokenAfterSwitch(current: string, returned: unknown): string {
  if (typeof returned !== "string") return current;
  const next = returned.trim();
  if (next === "") return current;
  return next;
}
