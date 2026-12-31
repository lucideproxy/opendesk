import assert from "node:assert/strict";
import { connect } from "node:net";
import {
  type ServerReady,
  type SignalingMessage,
  signalingProtocols,
  ToHost,
  ToViewer,
} from "@opendesk/protocol";
import * as v from "valibot";
import type { ContractServer } from "./server.ts";

const WAIT_MS = 5000;

type HandshakeOptions = { protocols: string[]; headers: Record<string, string> };
const HandshakeSocket = WebSocket as unknown as new (
  url: URL,
  options: HandshakeOptions,
) => WebSocket;

export type Role = "host" | "viewer";
type AnyMessage = v.InferOutput<typeof ToHost> | v.InferOutput<typeof ToViewer>;
type MessageOf<T extends AnyMessage["type"]> = Extract<AnyMessage, { type: T }>;

function signalPath(machineId: string, role: string): string {
  return `/api/signal/${machineId}?role=${role}`;
}

export function upgradeStatus(
  server: ContractServer,
  machineId: string,
  role: string,
  token: string | null,
  headers: Record<string, string> = {},
): Promise<{ status: number; protocol: string | undefined }> {
  const { hostname, port } = new URL(server.baseUrl);
  const protocols = token === null ? "opendesk.v1" : signalingProtocols(token).join(", ");
  const request = [
    `GET ${signalPath(machineId, role)} HTTP/1.1`,
    `Host: ${hostname}:${port}`,
    "Connection: Upgrade",
    "Upgrade: websocket",
    "Sec-WebSocket-Version: 13",
    `Sec-WebSocket-Key: ${btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(16))))}`,
    `Sec-WebSocket-Protocol: ${protocols}`,
    ...Object.entries(headers).map(([name, value]) => `${name}: ${value}`),
    "",
    "",
  ].join("\r\n");
  return new Promise((resolve, reject) => {
    const socket = connect(Number(port), hostname, () => socket.write(request));
    let received = "";
    socket.setTimeout(WAIT_MS, () => socket.destroy(new Error("no upgrade response")));
    socket.on("error", reject);
    socket.on("data", (chunk) => {
      received += chunk.toString("latin1");
      if (!received.includes("\r\n\r\n")) return;
      const status = Number(/^HTTP\/1\.1 (\d{3})/.exec(received)?.[1]);
      const protocol = /^sec-websocket-protocol: *(.+?)\r$/im.exec(received)?.[1];
      socket.destroy();
      resolve({ status, protocol });
    });
  });
}

export class SignalingSocket {
  readonly #socket: WebSocket;
  readonly #role: Role;
  readonly #received: string[] = [];
  readonly #closed: Promise<number>;
  #wake: () => void = () => {};

  constructor(
    server: ContractServer,
    machineId: string,
    role: Role,
    token: string,
    headers: Record<string, string> = {},
  ) {
    const url = new URL(signalPath(machineId, role), server.baseUrl);
    url.protocol = "ws:";
    this.#role = role;
    this.#socket = new HandshakeSocket(url, { protocols: signalingProtocols(token), headers });
    this.#socket.addEventListener("message", (event: MessageEvent<string>) => {
      this.#received.push(event.data);
      this.#wake();
    });
    this.#closed = new Promise((resolve) => {
      this.#socket.addEventListener("close", (event) => resolve(event.code));
    });
  }

  async nextText(): Promise<string> {
    const deadline = Date.now() + WAIT_MS;
    while (this.#received.length === 0) {
      const remaining = deadline - Date.now();
      assert.ok(remaining > 0, `${this.#role} received nothing`);
      await new Promise<void>((resolve) => {
        const timer = setTimeout(resolve, remaining);
        this.#wake = () => {
          clearTimeout(timer);
          resolve();
        };
      });
    }
    return this.#received.shift() ?? "";
  }

  async next<const T extends AnyMessage["type"]>(type: T): Promise<MessageOf<T>> {
    const text = await this.nextText();
    const schema = this.#role === "host" ? ToHost : ToViewer;
    const message: AnyMessage = v.parse(schema, JSON.parse(text));
    assert.equal(message.type, type, text);
    return message as MessageOf<T>;
  }

  send(message: SignalingMessage): void {
    this.sendRaw(JSON.stringify(message));
  }

  sendRaw(data: string | Uint8Array<ArrayBuffer>): void {
    this.#socket.send(data);
  }

  async expectNothingPending(): Promise<void> {
    this.sendRaw("ping");
    assert.equal(await this.nextText(), "pong");
  }

  pendingCount(): number {
    return this.#received.length;
  }

  closeCode(): Promise<number> {
    return this.#closed;
  }

  async close(): Promise<void> {
    this.#socket.close(1000);
    await this.#closed;
  }
}

export async function openSocket(
  server: ContractServer,
  machineId: string,
  role: Role,
  token: string,
  headers?: Record<string, string>,
): Promise<{ socket: SignalingSocket; ready: v.InferOutput<typeof ServerReady> }> {
  const socket = new SignalingSocket(server, machineId, role, token, headers);
  return { socket, ready: await socket.next("server.ready") };
}
