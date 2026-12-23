import type { EndCode } from "@dididesk/protocol";
import type { ErrorCode } from "../errors.ts";

const FINAL: ReadonlySet<ErrorCode> = new Set([
  "tampered",
  "unauthorized",
  "access-removed",
  "busy",
  "unsupported-codec",
  "replaced",
  "host-stopped",
]);
const EXPECTED_ENDINGS: ReadonlySet<ErrorCode> = new Set(["replaced", "host-stopped"]);

export function isFinal(code: ErrorCode): boolean {
  return FINAL.has(code);
}

export function isExpectedEnding(code: ErrorCode): boolean {
  return EXPECTED_ENDINGS.has(code);
}

export function endCodeFor(code: ErrorCode): EndCode {
  if (code === "tampered") return "tampered";
  if (code === "routes-failed" || code === "connection-lost") return "route-failed";
  return "viewer-left";
}
