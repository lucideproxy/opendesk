import type { Server, ServerWebSocket, WebSocketHandler } from "bun";
import type { SignalingHub } from "../../src/signaling/hub.ts";
import type { Peer, RoomConnection } from "../../src/signaling/peers.ts";
import type { WakeAt } from "../../src/signaling/relay-leases.ts";
import { type RoomServices, SignalingRoom } from "../../src/signaling/room.ts";

type SocketData = { peer: Peer };
type Room = { room: SignalingRoom; sockets: Set<ServerWebSocket<SocketData>> };

function toConnection(socket: ServerWebSocket<SocketData>): RoomConnection {
  return {
    peer: socket.data.peer,
    savePeer: (peer) => {
      socket.data.peer = peer;
    },
    send: (text) => {
      socket.send(text);
    },
    close: (code, reason) => socket.close(code, reason),
  };
}

export function createBunHub(services: RoomServices, server: () => Server<SocketData>) {
  const rooms = new Map<string, Room>();
  const alarms = new Map<string, Timer>();

  const wakeAt: WakeAt = (machineId, at) => {
    clearTimeout(alarms.get(machineId));
    const wait = Math.max(0, at - services.clock.now().getTime());
    const alarm = setTimeout(() => void roomOf(machineId).room.wake(machineId), wait);
    alarms.set(machineId, alarm.unref());
    return Promise.resolve();
  };

  function roomOf(machineId: string): Room {
    const existing = rooms.get(machineId);
    if (existing) return existing;
    const sockets = new Set<ServerWebSocket<SocketData>>();
    const connections = () =>
      [...sockets].filter((socket) => socket.readyState === WebSocket.OPEN).map(toConnection);
    const created = { sockets, room: new SignalingRoom(services, connections, wakeAt) };
    rooms.set(machineId, created);
    return created;
  }

  const hub: SignalingHub = {
    connect(request, peer) {
      const headers = { "sec-websocket-protocol": "dididesk.v1" };
      const upgraded = server().upgrade(request, { data: { peer }, headers });
      return Promise.resolve(new Response(null, { status: upgraded ? 101 : 400 }));
    },
    onlineMachines: (ids) =>
      Promise.resolve(new Set(ids.filter((id) => rooms.get(id)?.room.hostOnline()))),
    endSessions: async (id) => rooms.get(id)?.room.endSessions(),
    disconnectMachine: async (id) => rooms.get(id)?.room.disconnectAll(),
    disconnectIssuer: async (id, issuer) => rooms.get(id)?.room.disconnectIssuer(issuer),
  };
  const websocket: WebSocketHandler<SocketData> = {
    async open(socket) {
      const { room, sockets } = roomOf(socket.data.peer.machineId);
      sockets.add(socket);
      await room.join(toConnection(socket));
    },
    async message(socket, data) {
      await roomOf(socket.data.peer.machineId).room.receive(toConnection(socket), data);
    },
    async close(socket) {
      const { room, sockets } = roomOf(socket.data.peer.machineId);
      sockets.delete(socket);
      await room.leave(socket.data.peer);
    },
  };
  return { hub, websocket };
}
