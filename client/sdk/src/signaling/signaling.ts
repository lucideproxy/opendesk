import {
  type FromViewer,
  parseMessage,
  type ServerReady,
  signalingProtocols,
  ToViewer,
} from "@dididesk/protocol";
import type { InferOutput } from "valibot";
import { accessRemoved, DidideskError } from "../errors.ts";
import { signalingEndpoint } from "../server-url.ts";
import { Heartbeat } from "./heartbeat.ts";

const ACCESS_REMOVED = 4001;

export type ReadyMessage = InferOutput<typeof ServerReady>;

export type SignalingOptions = {
  serverUrl: string | URL;
  machineId: string;
  grant: string;
  readyTimeoutMs: number;
  pingIntervalMs: number;
};

export type SignalingHandlers = {
  message: (message: ToViewer) => void;
  closed: (error: DidideskError) => void;
};

function unreachable(message: string): DidideskError {
  return new DidideskError("server-unreachable", message);
}

function explainClose({ code }: CloseEvent): DidideskError {
  return code === ACCESS_REMOVED
    ? accessRemoved()
    : unreachable("The server closed the connection");
}

export class Signaling {
  private readonly lifetime = new AbortController();
  private readonly socket: WebSocket;
  private readonly readiness = Promise.withResolvers<ReadyMessage>();
  private readonly heartbeatIntervalMs: number;
  private heartbeat: Heartbeat | null = null;
  private readonly readyTimer: ReturnType<typeof setTimeout>;
  private readonly subscribers = new Set<SignalingHandlers>();

  constructor(options: SignalingOptions) {
    this.socket = new WebSocket(
      signalingEndpoint(options.serverUrl, options.machineId),
      signalingProtocols(options.grant),
    );
    this.heartbeatIntervalMs = options.pingIntervalMs;
    const { signal } = this.lifetime;
    this.socket.addEventListener("message", (event) => this.receive(event.data), { signal });
    this.socket.addEventListener("close", (event) => this.drop(explainClose(event)), { signal });
    this.readyTimer = setTimeout(
      () => this.drop(unreachable("The server did not answer in time")),
      options.readyTimeoutMs,
    );
  }

  ready(): Promise<ReadyMessage> {
    return this.readiness.promise;
  }

  subscribe(handlers: SignalingHandlers): () => void {
    this.subscribers.add(handlers);
    return () => {
      this.subscribers.delete(handlers);
    };
  }

  send(message: FromViewer): void {
    this.sendText(JSON.stringify(message));
  }

  throwIfClosed(): void {
    this.lifetime.signal.throwIfAborted();
  }

  close(error = unreachable("The connection was closed")): void {
    this.drop(error);
  }

  private sendText(text: string): void {
    if (this.socket.readyState === WebSocket.OPEN) this.socket.send(text);
  }

  private receive(data: unknown): void {
    this.heartbeat?.heard();
    if (typeof data !== "string") return;
    const message = parseMessage(ToViewer, data);
    if (!message) return;
    if (message.type === "server.ready") {
      clearTimeout(this.readyTimer);
      this.heartbeat ??= new Heartbeat(
        this.heartbeatIntervalMs,
        () => this.sendText("ping"),
        () => this.drop(unreachable("The server stopped answering")),
      );
      this.readiness.resolve(message);
      return;
    }
    for (const handlers of [...this.subscribers]) handlers.message(message);
  }

  private drop(error: DidideskError): void {
    if (this.lifetime.signal.aborted) return;
    this.lifetime.abort(error);
    clearTimeout(this.readyTimer);
    this.heartbeat?.stop();
    this.socket.close();
    this.readiness.reject(error);
    const subscribers = [...this.subscribers];
    this.subscribers.clear();
    for (const handlers of subscribers) handlers.closed(error);
  }
}
