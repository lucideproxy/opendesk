import type { CloseReason, SessionState } from "@opendesk/react";
import { ROUTE_PHRASES } from "../../lib/routes.ts";

export type NextStep = "retry" | "sign-in" | "reload" | "none";

export type StatusCopy = {
  title: string;
  detail: string;
  working: boolean;
  next: NextStep;
  retryLabel?: string;
};

type Ending = Omit<StatusCopy, "working">;

const ENDINGS: Record<CloseReason, (name: string) => Ending> = {
  "viewer-left": (name) => ({
    title: "Disconnected",
    detail: `You left the session with ${name}.`,
    next: "retry",
    retryLabel: "Connect again",
  }),
  "access-removed": (name) => ({
    title: "You were disconnected",
    detail: `Someone ended your session with ${name}.`,
    next: "retry",
    retryLabel: "Reconnect",
  }),
  "host-offline": (name) => ({
    title: `${name} is offline`,
    detail: "Check that it's powered on, awake and running OpenDesk, then try again.",
    next: "retry",
  }),
  "routes-failed": (name) => ({
    title: `Couldn't reach ${name}`,
    detail: "None of the routes connected. A firewall on either side may be blocking them.",
    next: "retry",
  }),
  "connection-lost": (name) => ({
    title: "Connection lost",
    detail: `The link to ${name} dropped and didn't come back.`,
    next: "retry",
    retryLabel: "Reconnect",
  }),
  tampered: (name) => ({
    title: "Security check failed",
    detail: `The connection didn't prove it reached ${name}, so it was closed. Something between you and the Mac may have changed it. Try again from a network you trust.`,
    next: "retry",
  }),
  unauthorized: (name) => ({
    title: "This browser lost access",
    detail: `Sign in again to connect to ${name}.`,
    next: "sign-in",
  }),
  busy: (name) => ({
    title: `${name} is in use`,
    detail: "Someone else is connected. Try again when they've finished.",
    next: "retry",
  }),
  replaced: (name) => ({
    title: "Moved to another window",
    detail: `You connected to ${name} from another tab or browser.`,
    next: "retry",
    retryLabel: "Use it here",
  }),
  "host-stopped": (name) => ({
    title: `${name} ended the session`,
    detail: "Someone disconnected you on the Mac, or OpenDesk was closed there.",
    next: "retry",
    retryLabel: "Reconnect",
  }),
  "capture-unavailable": (name) => ({
    title: `${name} can't share its screen`,
    detail: "Allow screen recording for OpenDesk on that Mac, then try again.",
    next: "retry",
  }),
  "unsupported-codec": () => ({
    title: "This browser can't play the video",
    detail: "Use a current version of Chrome, Edge or Safari.",
    next: "none",
  }),
  "unsupported-browser": () => ({
    title: "This browser is too old",
    detail: "Update it, or use a current version of Chrome, Edge or Safari.",
    next: "none",
  }),
  "grant-failed": () => ({
    title: "Couldn't sign the request",
    detail: "This browser couldn't use its key. Reload the page and try again.",
    next: "reload",
  }),
  "server-unreachable": () => ({
    title: "Can't reach the server",
    detail: "Check your internet connection, then try again.",
    next: "retry",
  }),
  "server-error": () => ({
    title: "The server had a problem",
    detail: "Try again in a moment. If it keeps happening, check the server's logs.",
    next: "retry",
  }),
  "rate-limited": () => ({
    title: "Too many attempts",
    detail: "Wait a minute, then try again.",
    next: "retry",
  }),
  internal: () => ({
    title: "Something went wrong",
    detail: "The session stopped unexpectedly. Try again, or reload the page.",
    next: "retry",
  }),
};

const MAY_BE_SIGNED_OUT: readonly CloseReason[] = [
  "access-removed",
  "server-unreachable",
  "unauthorized",
];

export function mayBeSignedOut(reason: CloseReason): boolean {
  return MAY_BE_SIGNED_OUT.includes(reason);
}

export function describeState(state: SessionState, name: string): StatusCopy | null {
  switch (state.status) {
    case "connected":
      return null;
    case "connecting":
      return {
        title: `Connecting to ${name}`,
        detail: state.route ? `Trying ${ROUTE_PHRASES[state.route]}.` : "Reaching the server.",
        working: true,
        next: "none",
      };
    case "reconnecting":
      return {
        title: `Reconnecting to ${name}`,
        detail: state.route
          ? `The connection dropped. Attempt ${state.retry}, trying ${ROUTE_PHRASES[state.route]}.`
          : `The connection dropped. Attempt ${state.retry} starts shortly.`,
        working: true,
        next: "none",
      };
    case "closed":
      return { working: false, ...ENDINGS[state.reason](name) };
  }
}
