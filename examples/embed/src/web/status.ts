import type { CloseReason, SessionState } from "@dididesk/react";

const CLOSED: Record<CloseReason, string> = {
  "viewer-left": "Disconnected",
  "grant-failed": "This site did not allow the connection",
  "host-offline": "The computer is offline",
  "server-unreachable": "The Dididesk server cannot be reached or refused the request",
  "server-error": "The Dididesk server had a problem",
  "rate-limited": "Too many attempts, wait a minute",
  "routes-failed": "No network route to the computer worked",
  "connection-lost": "The connection dropped",
  tampered: "The security check failed, so the connection was closed",
  unauthorized: "The computer refused this connection",
  "access-removed": "Your access to this computer was ended",
  busy: "Someone else is using the computer",
  replaced: "You connected from another window",
  "host-stopped": "The session was ended on the computer",
  "capture-unavailable": "The computer cannot share its screen",
  "unsupported-browser": "This browser is too old, or the page is not on HTTPS",
  "unsupported-codec": "This browser cannot play the video",
  internal: "Something went wrong",
};

export function describeState(state: SessionState): string {
  switch (state.status) {
    case "connecting":
      return "Connecting";
    case "connected":
      return state.canControl ? "Connected" : "Connected, view only";
    case "reconnecting":
      return "Connection dropped, reconnecting";
    case "closed":
      return CLOSED[state.reason];
  }
}
