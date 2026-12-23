import { DidideskError } from "./errors.ts";

export function requireSecureContext(): void {
  if (typeof crypto.subtle !== "undefined") return;
  throw new DidideskError(
    "insecure-context",
    "Browsers allow this only on secure pages. Open the page over HTTPS or on localhost",
  );
}
