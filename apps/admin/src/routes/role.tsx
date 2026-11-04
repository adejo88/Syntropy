import { createContext, useContext } from "react";
import type { PlatformRole } from "../api/console";

// The live role from /v1/platform/me. The API enforces it; the UI only hides
// write controls for support. Unknown is treated as support.
export const RoleContext = createContext<PlatformRole | "">("");

export function useCanWrite(): boolean {
  return useContext(RoleContext) === "superadmin";
}
