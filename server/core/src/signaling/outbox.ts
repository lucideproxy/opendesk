import type { ServerErrorCode, SignalingMessage } from "@opendesk/protocol";
import type { RoomConnection } from "./peers.ts";

const ERROR_MESSAGES: Record<ServerErrorCode, string> = {
  "bad-message": "the message is not valid",
  "host-offline": "the computer is offline",
  "route-unavailable": "this route is not available",
  "relay-limit": "the relay limit is reached",
  "rate-limited": "too many session requests",
  internal: "the server failed",
};

export function send(connection: RoomConnection, message: SignalingMessage): void {
  connection.send(JSON.stringify(message));
}

export function sendError(
  connection: RoomConnection,
  code: ServerErrorCode,
  request?: { sessionId: string; attempt: number },
): void {
  send(connection, {
    type: "server.error",
    code,
    message: ERROR_MESSAGES[code],
    ...(request && { sessionId: request.sessionId, attempt: request.attempt }),
  });
}
