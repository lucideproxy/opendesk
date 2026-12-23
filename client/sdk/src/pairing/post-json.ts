import { ApiError, type ApiErrorCode } from "@dididesk/protocol";
import { type GenericSchema, type InferOutput, safeParse } from "valibot";
import { type ErrorCode, DidideskError } from "../errors.ts";
import { serverEndpoint } from "../server-url.ts";

export type Server = { serverUrl: string | URL; authorization: string | undefined };
type Call<Schema> = { path: string; body: object; schema: Schema };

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

export async function postJson<const Schema extends GenericSchema>(
  { serverUrl, authorization }: Server,
  { path, body, schema }: Call<Schema>,
): Promise<InferOutput<Schema>> {
  const response = await send(serverEndpoint(serverUrl, path), body, authorization);
  const payload = await readJson(response);
  if (!response.ok) throw describeRefusal(response.status, payload);
  const result = safeParse(schema, payload);
  if (!result.success) {
    throw new DidideskError("server-error", "The server sent an unexpected answer");
  }
  return result.output;
}

async function send(url: URL, body: object, authorization: string | undefined): Promise<Response> {
  const access: RequestInit = authorization
    ? { headers: { "content-type": "application/json", authorization } }
    : { headers: { "content-type": "application/json" }, credentials: "include" };
  try {
    return await fetch(url, { ...access, method: "POST", body: JSON.stringify(body) });
  } catch (cause) {
    throw new DidideskError("server-unreachable", "The server could not be reached", { cause });
  }
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new DidideskError("server-error", `The server answered with ${response.status}`, {
      cause,
    });
  }
}

function describeRefusal(status: number, payload: unknown): DidideskError {
  const refusal = safeParse(ApiError, payload);
  if (!refusal.success) {
    return new DidideskError("server-error", `The server answered with ${status}`);
  }
  const { code, message } = refusal.output.error;
  return new DidideskError(ERROR_CODES[code], code === "conflict" ? ALREADY_CLAIMED : message);
}
