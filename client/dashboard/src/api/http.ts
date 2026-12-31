import type { ApiErrorCode } from "@opendesk/protocol";
import { UserFacingError } from "../lib/errors.ts";
import { confirmSession } from "./session-check.ts";

export type RequestErrorCode = ApiErrorCode | "network";

export class RequestError extends UserFacingError {
  override name = "RequestError";

  constructor(
    readonly code: RequestErrorCode,
    message: string,
  ) {
    super(message);
  }
}

async function errorFrom(response: Response): Promise<RequestError> {
  const body = (await response.json().catch(() => null)) as {
    error?: { code?: ApiErrorCode; message?: string };
  } | null;
  const code = body?.error?.code ?? (response.status === 401 ? "unauthorized" : "internal");
  const message = body?.error?.message ?? `The server answered with error ${response.status}.`;
  return new RequestError(code, message);
}

export async function request<T>(
  method: string,
  path: string,
  {
    body,
    signal,
    expectedUserId,
  }: { body?: unknown; signal?: AbortSignal; expectedUserId?: string } = {},
): Promise<T> {
  const headers: Record<string, string> = {};
  const init: RequestInit = { method, credentials: "same-origin", headers };
  if (expectedUserId !== undefined) headers["x-opendesk-expected-user"] = expectedUserId;
  if (signal) init.signal = signal;
  if (body !== undefined) {
    headers["content-type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  const response = await fetch(path, init).catch(() => {
    throw new RequestError("network", "Can't reach the server. Check your connection and retry.");
  });
  if (!response.ok) {
    const error = await errorFrom(response);
    if (error.code === "unauthorized") await confirmSession();
    throw error;
  }
  const text = await response.text();
  return (text ? JSON.parse(text) : undefined) as T;
}
