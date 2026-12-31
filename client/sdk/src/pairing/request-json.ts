import { ApiError, type ApiErrorCode } from "@opendesk/protocol";
import { type GenericSchema, type InferOutput, safeParse } from "valibot";
import type { Fetch } from "../account/api.ts";
import { type ErrorCode, OpenDeskError } from "../errors.ts";
import { serverEndpoint } from "../server-url.ts";

export type Server = {
  serverUrl: string | URL;
  authorization: string | undefined;
  fetch?: Fetch | undefined;
  signal?: AbortSignal | undefined;
};
type Call<Schema> = { path: string; body?: object; schema: Schema };

const ALREADY_CLAIMED =
  "Someone else already used this pairing code. Remove their access on the computer, then pair again";

const ERROR_CODES: Record<ApiErrorCode, ErrorCode> = {
  "bad-request": "server-error",
  unauthorized: "unauthorized",
  forbidden: "unauthorized",
  "not-found": "pairing-not-found",
  conflict: "pairing-claimed",
  expired: "pairing-expired",
  "rate-limited": "rate-limited",
  internal: "server-error",
};

export async function requestJson<const Schema extends GenericSchema>(
  server: Server,
  { path, body, schema }: Call<Schema>,
): Promise<InferOutput<Schema>> {
  const response = await send(server, path, body);
  const payload = await readJson(response);
  if (!response.ok) throw describeRefusal(response.status, payload);
  const result = safeParse(schema, payload);
  if (!result.success) {
    throw new OpenDeskError("server-error", "The server sent an unexpected answer");
  }
  return result.output;
}

async function send(
  { serverUrl, authorization, fetch: transport, signal }: Server,
  path: string,
  body: object | undefined,
): Promise<Response> {
  const url = serverEndpoint(serverUrl, path);
  signal?.throwIfAborted();
  const headers = {
    ...(body && { "content-type": "application/json" }),
    ...(authorization && { authorization }),
  };
  try {
    return await (transport ?? fetch)(url, {
      headers,
      ...(signal && { signal }),
      ...(!authorization && { credentials: "include" }),
      ...(body && { method: "POST", body: JSON.stringify(body) }),
    });
  } catch (cause) {
    signal?.throwIfAborted();
    throw new OpenDeskError("server-unreachable", "The server could not be reached", { cause });
  }
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new OpenDeskError("server-error", `The server answered with ${response.status}`, {
      cause,
    });
  }
}

function describeRefusal(status: number, payload: unknown): OpenDeskError {
  const refusal = safeParse(ApiError, payload);
  if (!refusal.success) {
    return new OpenDeskError("server-error", `The server answered with ${status}`);
  }
  const { code, message } = refusal.output.error;
  return new OpenDeskError(ERROR_CODES[code], code === "conflict" ? ALREADY_CLAIMED : message);
}
