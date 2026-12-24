import { afterAll, beforeAll, expect, test } from "bun:test";
import { contractEnvironment, type ContractServer } from "./contract/index.ts";
import { createDeviceUser, grantFor, pairHost } from "./contract/support/people.ts";
import { SignalingSocket } from "./contract/support/socket.ts";
import { startBunServerWith } from "./support/bun-server.ts";

let server: ContractServer;
let admitted = Promise.withResolvers<null>();
let removed = Promise.withResolvers<null>();

beforeAll(async () => {
  server = await startBunServerWith(contractEnvironment, {
    wrapHub: (hub) => ({
      ...hub,
      connect: async (request, peer) => {
        admitted.resolve(null);
        await removed.promise;
        return hub.connect(request, peer);
      },
    }),
  });
});
afterAll(() => server.stop());

test("a removal between admission and joining is caught for viewers and hosts", async () => {
  for (const role of ["viewer", "host"] as const) {
    const issuer = await createDeviceUser(server);
    const machine = await pairHost(server, issuer);
    const { machineId } = machine;
    const token = role === "host" ? await machine.token() : await grantFor(issuer.key, machineId);
    admitted = Promise.withResolvers();
    removed = Promise.withResolvers();
    const socket = new SignalingSocket(server, machineId, role, token);
    await admitted.promise;
    const path =
      role === "host" ? `/api/machines/${machineId}` : `/api/devices/${issuer.key.publicKey}`;
    expect((await issuer.client.delete(path)).status).toBe(204);
    removed.resolve(null);
    expect(await socket.closeCode()).toBe(4001);
    expect(socket.pendingCount()).toBe(0);
  }
});
