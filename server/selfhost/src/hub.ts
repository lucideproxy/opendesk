import { SIGNALING_PROTOCOL } from "@dididesk/protocol";
import {
  type Log,
  type Peer,
  type RoomConnection,
  type RoomServices,
  type SignalingHub,
  SignalingRoom,
} from "@dididesk/server";
import type { Server, ServerWebSocket, WebSocketHandler } from "bun";
import { createAlarms } from "./alarms.ts";
import { describeError } from "./errors.ts";

export type SocketData = { peer: Peer; connection?: Connection };
type Socket = ServerWebSocket<SocketData>;
type Occupancy = { room: SignalingRoom; connections: Set<Connection> };

const GOING_AWAY = { code: 1001, reason: "the server is shutting down" };
const FAILED = { code: 1011, reason: "the server failed" };

class Connection implements RoomConnection {
  readonly #socket: Socket;
  readonly #detach: (connection: Connection) => void;

  constructor(socket: Socket, detach: (connection: Connection) => void) {
    this.#socket = socket;
    this.#detach = detach;
  }

  get peer(): Peer {
    return this.#socket.data.peer;
  }

  savePeer(peer: Peer): void {
    this.#socket.data.peer = peer;
  }

  send(text: string): void {
    this.#socket.send(text);
  }

  get open(): boolean {
    return this.#socket.readyState === WebSocket.OPEN;
  }

  close(code: number, reason: string): void {
    this.#socket.close(code, reason);
    this.#detach(this);
  }
}

export type MemoryHub = SignalingHub & {
  websocket: WebSocketHandler<SocketData>;
  resumeLeases(machineIds: readonly string[]): void;
  close(): Promise<void>;
};

export function createMemoryHub(
  services: RoomServices,
  server: () => Server<SocketData>,
  log: Log,
): MemoryHub {
  const occupied = new Map<string, Occupancy>();
  const pending = new Set<Promise<void>>();
  let closing = false;

  const alarms = createAlarms(services.clock, wake);

  function track(work: Promise<void>, machineId: string, connection?: Connection): void {
    const settled = work.catch((error: unknown) => {
      const message = "signaling failed";
      log({ level: "error", message, machineId, error: describeError(error) });
      connection?.close(FAILED.code, FAILED.reason);
    });
    pending.add(settled);
    void settled.finally(() => pending.delete(settled));
  }

  function detach(connection: Connection): void {
    const { peer } = connection;
    const occupancy = occupied.get(peer.machineId);
    if (!occupancy?.connections.delete(connection)) return;
    if (occupancy.connections.size === 0) occupied.delete(peer.machineId);
    track(occupancy.room.leave(peer), peer.machineId, connection);
  }

  function createOccupancy(): Occupancy {
    const connections = new Set<Connection>();
    const openConnections = () => [...connections].filter((connection) => connection.open);
    const room = new SignalingRoom(services, openConnections, alarms.wakeAt);
    return { connections, room };
  }

  function occupy(machineId: string): Occupancy {
    const occupancy = occupied.get(machineId) ?? createOccupancy();
    occupied.set(machineId, occupancy);
    return occupancy;
  }

  function wake(machineId: string): void {
    const { room } = occupied.get(machineId) ?? createOccupancy();
    track(room.wake(machineId), machineId);
  }

  return {
    websocket: {
      maxPayloadLength: 256 * 1024,
      open(socket) {
        const connection = new Connection(socket, detach);
        socket.data.connection = connection;
        const occupancy = occupy(socket.data.peer.machineId);
        occupancy.connections.add(connection);
        track(occupancy.room.join(connection), socket.data.peer.machineId, connection);
      },
      message(socket, data) {
        const { connection, peer } = socket.data;
        const occupancy = occupied.get(peer.machineId);
        if (!connection || !occupancy?.connections.has(connection)) return;
        track(occupancy.room.receive(connection, data), peer.machineId, connection);
      },
      close(socket) {
        if (socket.data.connection) detach(socket.data.connection);
      },
    },
    connect(request, peer) {
      const upgraded =
        !closing &&
        server().upgrade(request, {
          data: { peer },
          headers: { "sec-websocket-protocol": SIGNALING_PROTOCOL },
        });
      if (!upgraded) return Promise.reject(new Error("the WebSocket upgrade failed"));
      return Promise.resolve(new Response(null, { status: 101 }));
    },
    onlineMachines(machineIds) {
      const online = machineIds.filter((id) => occupied.get(id)?.room.hostOnline());
      return Promise.resolve(new Set(online));
    },
    async endSessions(machineId) {
      await occupied.get(machineId)?.room.endSessions();
    },
    async disconnectMachine(machineId) {
      await occupied.get(machineId)?.room.disconnectAll();
    },
    async disconnectIssuer(machineId, issuer) {
      await occupied.get(machineId)?.room.disconnectIssuer(issuer);
    },
    resumeLeases(machineIds) {
      for (const machineId of machineIds) wake(machineId);
    },
    async close() {
      closing = true;
      alarms.stop();
      for (const { connections } of [...occupied.values()]) {
        for (const connection of [...connections]) {
          connection.close(GOING_AWAY.code, GOING_AWAY.reason);
        }
      }
      while (pending.size > 0) await Promise.all(pending);
    },
  };
}
