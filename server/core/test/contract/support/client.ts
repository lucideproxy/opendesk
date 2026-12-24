import assert from "node:assert/strict";
import { ApiError, type ApiErrorCode } from "@opendesk/protocol";
import * as v from "valibot";
import { type ContractServer, PUBLIC_ORIGIN } from "./server.ts";

export type Reply = { status: number; headers: Headers; body: unknown };
export type RequestOptions = { body?: unknown; headers?: Record<string, string> };

function randomAddress(): string {
  const [a = 0, b = 0, c = 0] = crypto.getRandomValues(new Uint8Array(3));
  return `10.${a}.${b}.${c}`;
}

function parseBody(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

export class ApiClient {
  readonly #server: ContractServer;
  readonly #headers: Record<string, string>;
  readonly #cookies = new Map<string, string>();

  constructor(server: ContractServer, headers: Record<string, string> = {}) {
    this.#server = server;
    this.#headers = {
      origin: PUBLIC_ORIGIN,
      ...server.clientHeaders(randomAddress()),
      ...headers,
    };
  }

  request(method: string, path: string, options: RequestOptions = {}): Promise<Reply> {
    if (options.body === undefined) return this.send(method, path, undefined, options.headers);
    const headers = { "content-type": "application/json", ...options.headers };
    return this.send(method, path, JSON.stringify(options.body), headers);
  }

  async send(
    method: string,
    path: string,
    text: string | undefined,
    headers: Record<string, string> = {},
  ): Promise<Reply> {
    const cookie = [...this.#cookies].map(([name, value]) => `${name}=${value}`).join("; ");
    const response = await fetch(new URL(path, this.#server.baseUrl), {
      method,
      redirect: "manual",
      headers: { ...this.#headers, ...(cookie && { cookie }), ...headers },
      ...(text !== undefined && { body: text }),
    });
    for (const line of response.headers.getSetCookie()) this.#storeCookie(line);
    const body = parseBody(await response.text());
    return { status: response.status, headers: response.headers, body };
  }

  get(path: string, options?: RequestOptions): Promise<Reply> {
    return this.request("GET", path, options);
  }

  post(path: string, body: unknown): Promise<Reply> {
    return this.request("POST", path, { body });
  }

  delete(path: string): Promise<Reply> {
    return this.request("DELETE", path);
  }

  #storeCookie(line: string): void {
    const [, name, value] = /^([^=]+)=([^;]*)/.exec(line) ?? [];
    if (name !== undefined && value !== undefined) this.#cookies.set(name, value);
  }
}

export function expectBody<const S extends v.GenericSchema>(
  reply: Reply,
  status: number,
  schema: S,
): v.InferOutput<S> {
  assert.equal(reply.status, status, JSON.stringify(reply.body));
  return v.parse(schema, reply.body);
}

export function expectError(reply: Reply, status: number, code: ApiErrorCode): void {
  assert.equal(expectBody(reply, status, ApiError).error.code, code);
}
