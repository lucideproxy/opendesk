import { afterAll, beforeAll, expect, test } from "bun:test";
import { Machine } from "@opendesk/protocol";
import * as v from "valibot";
import {
  contractEnvironment,
  type ContractServer,
  PUBLIC_ORIGIN,
} from "./contract/support/server.ts";
import { ApiClient, expectBody } from "./contract/support/client.ts";
import {
  claimPairing,
  createDeviceUser,
  createHost,
  type Host,
  type Issuer,
  openPairing,
  pairHost,
} from "./contract/support/people.ts";
import { startBunServerWith } from "./support/bun-server.ts";

let server: ContractServer;
let interrupt: (() => Promise<void>) | null = null;
let disconnected: string[] = [];

beforeAll(async () => {
  server = await startBunServerWith(contractEnvironment, {
    wrapHub: (hub) => ({
      ...hub,
      disconnectMachine: async (machineId) => {
        const run = interrupt;
        interrupt = null;
        await run?.();
        disconnected.push(machineId);
        return hub.disconnectMachine(machineId);
      },
    }),
  });
});
afterAll(() => server.stop());

async function retire(host: Host) {
  const token = await host.token(`${PUBLIC_ORIGIN}/api/host/retire`);
  const headers = { authorization: `Bearer ${token}` };
  return new ApiClient(server).request("POST", "/api/host/retire", { headers });
}

async function keysOf({ client }: Issuer) {
  const machines = expectBody(await client.get("/api/machines"), 200, v.array(Machine));
  return machines.map(({ hostKey }) => hostKey);
}

test("a registration made while the old one retires survives", async () => {
  const issuer = await createDeviceUser(server);
  const old = await pairHost(server, issuer);
  const current = await createHost(server, old.machineId);
  interrupt = async () => {
    expect((await issuer.client.delete(`/api/machines/${old.machineId}`)).status).toBe(204);
    const { pairingId } = await openPairing(current);
    expect((await claimPairing(current, issuer, pairingId)).status).toBe(200);
    disconnected = [];
  };
  expect((await retire(old)).status).toBe(204);
  expect(await keysOf(issuer)).toEqual([current.key.publicKey]);
  expect(disconnected).toEqual([old.machineId]);
});

test("a computer stays registered when its room could not be reached", async () => {
  const issuer = await createDeviceUser(server);
  const host = await pairHost(server, issuer);
  interrupt = () => Promise.reject(new Error("the room is unreachable"));
  expect((await retire(host)).status).toBe(500);
  expect(await keysOf(issuer)).toEqual([host.key.publicKey]);
  expect((await retire(host)).status).toBe(204);
  expect(await keysOf(issuer)).toEqual([]);
});
