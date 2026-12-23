import type { Route } from "@dididesk/protocol";
import {
  type DidideskError,
  SESSION_ERROR_CODES,
  type SessionErrorCode,
  type TriedRoute,
} from "../errors.ts";

export type CloseReason = "viewer-left" | SessionErrorCode;

export type ClosedState =
  | { status: "closed"; reason: Exclude<CloseReason, "routes-failed"> }
  | { status: "closed"; reason: "routes-failed"; triedRoutes: readonly TriedRoute[] };

export type SessionState =
  | { status: "connecting"; route: Route | null }
  | { status: "connected"; route: Route; relayed: boolean; canControl: boolean }
  | { status: "reconnecting"; route: Route | null; retry: number }
  | ClosedState;

export function closedBy(error: DidideskError): ClosedState {
  const reason = SESSION_ERROR_CODES.find((code) => code === error.code) ?? "internal";
  if (reason !== "routes-failed") return { status: "closed", reason };
  return { status: "closed", reason, triedRoutes: error.triedRoutes };
}
