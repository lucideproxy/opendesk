import type { ToViewer } from "@dididesk/protocol";

export type Address = { sessionId: string; attempt: number };

export function isAccessRemoval(message: ToViewer, sessionId: string): boolean {
  return (
    message.type === "session.end" &&
    message.code === "access-removed" &&
    message.sessionId === sessionId
  );
}

export function isAddressedTo(message: ToViewer, { sessionId, attempt }: Address): boolean {
  if ("sessionId" in message && message.sessionId && message.sessionId !== sessionId) return false;
  return !("attempt" in message) || message.attempt === attempt;
}
