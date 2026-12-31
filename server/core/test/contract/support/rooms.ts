import { createDeviceUser, grantFor, type Host, type Issuer, pairHost } from "./people.ts";
import type { ContractServer } from "./server.ts";
import { openSocket } from "./socket.ts";

export async function openHost(
  server: ContractServer,
  host: Host,
  headers?: Record<string, string>,
) {
  return openSocket(server, host.machineId, "host", await host.token(), headers);
}

export async function openViewer(server: ContractServer, host: Host, issuer: Issuer) {
  const grant = await grantFor(
    issuer.key,
    host.machineId,
    issuer.subject ? { subject: issuer.subject } : {},
  );
  return { grant, ...(await openSocket(server, host.machineId, "viewer", grant)) };
}

export async function openRoom(server: ContractServer) {
  const issuer = await createDeviceUser(server);
  const machine = await pairHost(server, issuer);
  const host = await openHost(server, machine);
  const viewer = await openViewer(server, machine, issuer);
  return { issuer, machine, host: host.socket, viewer: viewer.socket, grant: viewer.grant };
}
