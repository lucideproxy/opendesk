import { DurableObject } from "cloudflare:workers";
import {
  createRoomServices,
  type Peer,
  type RoomConnection,
  SignalingRoom,
} from "@dididesk/server";
import { SIGNALING_PROTOCOL } from "@dididesk/protocol";
import type { WorkerEnvironment } from "./environment.ts";
import { readPeer } from "./peer-header.ts";
import { createServices } from "./services.ts";

function readAttachment(socket: WebSocket): Peer {
  return socket.deserializeAttachment() as Peer;
}

export class MachineRoom extends DurableObject<WorkerEnvironment> {
  readonly #room: SignalingRoom;

  constructor(context: DurableObjectState, environment: WorkerEnvironment) {
    super(context, environment);
    context.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
    this.#room = new SignalingRoom(
      createRoomServices(createServices(environment)),
      () =>
        context
          .getWebSockets()
          .filter((socket) => socket.readyState === WebSocket.OPEN)
          .map((socket) => this.#connectionOf(socket)),
      (_machineId, at) => context.storage.setAlarm(at),
    );
  }

  override async fetch(request: Request): Promise<Response> {
    const peer = readPeer(request);
    const { 0: client, 1: server } = new WebSocketPair();
    this.ctx.acceptWebSocket(server);
    server.serializeAttachment(peer);
    await this.#room.join(this.#connectionOf(server));
    const headers = { "sec-websocket-protocol": SIGNALING_PROTOCOL };
    return new Response(null, { status: 101, webSocket: client, headers });
  }

  override async webSocketMessage(socket: WebSocket, data: string | ArrayBuffer): Promise<void> {
    await this.#room.receive(this.#connectionOf(socket), data);
  }

  override async webSocketClose(socket: WebSocket): Promise<void> {
    const peer = readAttachment(socket);
    socket.close();
    await this.#room.leave(peer);
  }

  override async webSocketError(socket: WebSocket): Promise<void> {
    await this.#room.leave(readAttachment(socket));
  }

  override async alarm(): Promise<void> {
    const machineId = this.ctx.id.name;
    if (machineId === undefined) throw new Error("the room does not know its machine");
    await this.#room.wake(machineId);
  }

  hostOnline(): boolean {
    return this.#room.hostOnline();
  }

  async endSessions(): Promise<void> {
    await this.#room.endSessions();
  }

  async disconnectAll(): Promise<void> {
    await this.#room.disconnectAll();
  }

  async disconnectIssuer(issuer: string): Promise<void> {
    await this.#room.disconnectIssuer(issuer);
  }

  #connectionOf(socket: WebSocket): RoomConnection {
    return {
      peer: readAttachment(socket),
      savePeer: (peer) => socket.serializeAttachment(peer),
      send: (text) => socket.send(text),
      close: (code, reason) => socket.close(code, reason),
      automaticPongAt: () => this.ctx.getWebSocketAutoResponseTimestamp(socket)?.getTime() ?? null,
    };
  }
}
