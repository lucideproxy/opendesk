import { type ErrorCode, DidideskError } from "@dididesk/client";
import { UserFacingError } from "./lib/errors.ts";

export type ErrorMessages = Partial<Record<ErrorCode, string>>;

const FALLBACKS: ErrorMessages = {
  "server-unreachable": "Can't reach the server. Check your connection and try again.",
  "server-error": "The server couldn't finish this. Try again in a moment.",
  "rate-limited": "Too many attempts. Wait a minute, then try again.",
  "storage-unavailable":
    "This browser won't store keys. Leave private browsing, or allow site data for this page.",
  "unsupported-browser": "This browser is too old for Dididesk. Update it and try again.",
};

export async function withReadableErrors<T>(
  work: () => Promise<T>,
  messages: ErrorMessages,
): Promise<T> {
  try {
    return await work();
  } catch (cause) {
    if (!(cause instanceof DidideskError)) throw cause;
    const message = messages[cause.code] ?? FALLBACKS[cause.code];
    if (message) throw new UserFacingError(message);
    console.error(cause);
    throw new UserFacingError(`${cause.message}.`);
  }
}
