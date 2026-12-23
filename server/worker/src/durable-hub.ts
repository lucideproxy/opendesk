import type { SignalingHub } from "@dididesk/server";
import type { WorkerEnvironment } from "./environment.ts";
import { withPeer } from "./peer-header.ts";

export function createDurableHub({ MACHINE_ROOMS: rooms }: WorkerEnvironment): SignalingHub {
  return {
    connect: (request, peer) => rooms.getByName(peer.machineId).fetch(withPeer(request, peer)),
    async onlineMachines(machineIds) {
      const states = await Promise.all(
        machineIds.map(async (id) => ({ id, online: await rooms.getByName(id).hostOnline() })),
      );
      return new Set(states.filter(({ online }) => online).map(({ id }) => id));
    },
    endSessions: (machineId) => rooms.getByName(machineId).endSessions(),
    disconnectMachine: (machineId) => rooms.getByName(machineId).disconnectAll(),
    disconnectIssuer: (machineId, issuer) => rooms.getByName(machineId).disconnectIssuer(issuer),
  };
}
