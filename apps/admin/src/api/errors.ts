// Pure error helpers; no imports so node tests can load them.
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

// A role refusal (support trying a write) is not a lost session.
export function roleForbidden(err: unknown): boolean {
  return err instanceof ApiError && err.status === 403 && err.code === "PLATFORM_ROLE_FORBIDDEN";
}

export function authFailed(err: unknown): boolean {
  if (roleForbidden(err)) return false;
  return err instanceof ApiError && (err.status === 401 || err.status === 403);
}
