import type { Route } from "@dididesk/protocol";

export const SESSION_ERROR_CODES = [
  "unsupported-browser",
  "unsupported-codec",
  "grant-failed",
  "server-unreachable",
  "server-error",
  "rate-limited",
  "host-offline",
  "routes-failed",
  "connection-lost",
  "tampered",
  "unauthorized",
  "access-removed",
  "busy",
  "replaced",
  "host-stopped",
  "capture-unavailable",
  "internal",
] as const;

export type SessionErrorCode = (typeof SESSION_ERROR_CODES)[number];
export type WarningCode = "playback-blocked" | "keyboard-lock-failed";
export type SetupErrorCode =
  | "invalid-options"
  | "insecure-context"
  | "invalid-code"
  | "pairing-not-found"
  | "pairing-expired"
  | "pairing-claimed"
  | "proof-failed"
  | "storage-unavailable"
  | "timeout";

export type ErrorCode = SessionErrorCode | WarningCode | SetupErrorCode;

export type RouteFailure = "timeout" | "connection-failed" | "route-unavailable" | "relay-limit";

export type TriedRoute = { route: Route; reason: RouteFailure };

type Details = { cause?: unknown; triedRoutes?: readonly TriedRoute[] };

export class DidideskError extends Error {
  override readonly name = "DidideskError";
  readonly triedRoutes: readonly TriedRoute[];

  constructor(
    readonly code: ErrorCode,
    message: string,
    details: Details = {},
  ) {
    super(message, "cause" in details ? { cause: details.cause } : undefined);
    this.triedRoutes = details.triedRoutes ?? [];
  }
}

export class RouteError extends Error {
  override readonly name = "RouteError";

  constructor(
    readonly reason: RouteFailure,
    cause?: unknown,
  ) {
    super(`route failed: ${reason}`, { cause });
  }
}

export function toDidideskError(error: unknown): DidideskError {
  if (error instanceof DidideskError) return error;
  return new DidideskError("internal", "The session failed unexpectedly", { cause: error });
}

export function accessRemoved(): DidideskError {
  return new DidideskError("access-removed", "Access to this computer was removed");
}
