import { ApiError, type ApiErrorCode } from "@opendesk/protocol";
import {
  type GenericSchema,
  type InferOutput,
  object,
  optional,
  safeParse,
  string,
  undefined_,
} from "valibot";
import { type ErrorCode, OpenDeskError } from "../errors.ts";
import { serverEndpoint } from "../server-url.ts";

export const EXPECTED_USER_HEADER = "x-opendesk-expected-user";

export type Fetch = (url: URL, init: RequestInit) => Promise<Response>;
export type RequestOptions = { signal?: AbortSignal | undefined };

export type Call<Schema> = {
  method: "GET" | "POST" | "PATCH" | "DELETE";
  path: string;
  schema: Schema;
  body?: object;
  expectedUserId?: string;
  turnstileToken?: string | undefined;
  options: RequestOptions;
};

export const NoContent = undefined_();

const AuthRefusal = object({ code: optional(string()), message: optional(string()) });

const API_CODES: Record<ApiErrorCode, ErrorCode> = {
  "bad-request": "invalid-request",
  unauthorized: "unauthorized",
  forbidden: "forbidden",
  "not-found": "not-found",
  conflict: "conflict",
  expired: "invalid-request",
  "rate-limited": "rate-limited",
  internal: "server-error",
};

const AUTH_CODES = new Map<string, ErrorCode>([
  ["INVALID_EMAIL_OR_PASSWORD", "invalid-credentials"],
  ["EMAIL_NOT_VERIFIED", "email-unconfirmed"],
]);

const STATUS_CODES = new Map<number, ErrorCode>([
  [400, "invalid-request"],
  [401, "unauthorized"],
  [403, "forbidden"],
  [404, "not-found"],
  [429, "rate-limited"],
]);

export class AccountApi {
  constructor(
    readonly serverUrl: URL,
    readonly fetch: Fetch,
  ) {}

  async request<const Schema extends GenericSchema>(
    call: Call<Schema>,
  ): Promise<InferOutput<Schema>> {
    const { signal } = call.options;
    const response = await this.send(call);
    const payload = await readPayload(response, signal);
    if (!response.ok) throw describeRefusal(response.status, payload);
    const result = safeParse(call.schema, payload);
    if (!result.success) {
      throw new OpenDeskError("server-error", "The server sent an unexpected answer");
    }
    return result.output;
  }

  private async send<Schema>(call: Call<Schema>): Promise<Response> {
    const { method, path, body, expectedUserId, options } = call;
    const { signal } = options;
    signal?.throwIfAborted();
    const url = serverEndpoint(this.serverUrl, path);
    try {
      return await this.fetch(url, {
        method,
        credentials: "include",
        headers: {
          ...(call.turnstileToken && { "x-opendesk-turnstile": call.turnstileToken }),
          ...(body && { "content-type": "application/json" }),
          ...(expectedUserId !== undefined && { [EXPECTED_USER_HEADER]: expectedUserId }),
        },
        ...(body && { body: JSON.stringify(body) }),
        ...(signal && { signal }),
      });
    } catch (cause) {
      signal?.throwIfAborted();
      throw new OpenDeskError("server-unreachable", describeUnreachable(url), { cause });
    }
  }
}

async function readPayload(response: Response, signal: AbortSignal | undefined): Promise<unknown> {
  try {
    const text = await response.text();
    return text === "" ? undefined : JSON.parse(text);
  } catch (cause) {
    signal?.throwIfAborted();
    throw new OpenDeskError("server-error", `The server answered with ${response.status}`, {
      cause,
    });
  }
}

function describeUnreachable({ origin }: URL): string {
  const reached = typeof location === "undefined" || location.origin === origin;
  if (reached) return "The server could not be reached";
  return `The server could not be reached. Account requests only work from pages on ${origin}, or through your own fetch`;
}

function describeRefusal(status: number, payload: unknown): OpenDeskError {
  const refusal = safeParse(ApiError, payload);
  if (refusal.success) {
    const { code, message } = refusal.output.error;
    return new OpenDeskError(API_CODES[code], message);
  }
  const { code = "", message } = readAuthRefusal(payload);
  return new OpenDeskError(
    AUTH_CODES.get(code) ?? STATUS_CODES.get(status) ?? "server-error",
    message || `The server answered with ${status}`,
  );
}

function readAuthRefusal(payload: unknown): InferOutput<typeof AuthRefusal> {
  const result = safeParse(AuthRefusal, payload);
  return result.success ? result.output : {};
}
