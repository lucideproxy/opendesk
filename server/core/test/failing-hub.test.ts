import { afterAll, beforeAll, expect, test } from "bun:test";
import { contractEnvironment, type ContractServer } from "./contract/index.ts";
import {
  addProject,
  createDeviceUser,
  pairHost,
  projectClient,
  signUp,
} from "./contract/support/people.ts";
import { openHost } from "./contract/support/rooms.ts";
import { startBunServerWith } from "./support/bun-server.ts";

let server: ContractServer;
let failures = 0;

beforeAll(async () => {
  server = await startBunServerWith(contractEnvironment, {
    wrapHub: (hub) => ({
      ...hub,
      disconnectMachine: (machineId) => {
        failures -= 1;
        if (failures >= 0) return Promise.reject(new Error("the room is unreachable"));
        return hub.disconnectMachine(machineId);
      },
    }),
  });
});
afterAll(() => server.stop());

test("a computer can be deleted again after its room could not be reached", async () => {
  const issuer = await createDeviceUser(server);
  const machine = await pairHost(server, issuer);
  const { socket } = await openHost(server, machine);
  const path = `/api/machines/${machine.machineId}`;
  failures = 1;
  expect((await issuer.client.delete(path)).status).toBe(500);
  expect((await issuer.client.delete(path)).status).toBe(204);
  expect(await socket.closeCode()).toBe(4001);
  expect((await issuer.client.delete(path)).status).toBe(404);
});

test("a project can be deleted again after a room could not be reached", async () => {
  const owner = await signUp(server);
  const key = await addProject(owner);
  const machine = await pairHost(server, await projectClient(server, key, "customer-1"));
  const { socket } = await openHost(server, machine);
  const path = `/api/projects/${key.publicKey}`;
  failures = 1;
  expect((await owner.delete(path)).status).toBe(500);
  expect((await owner.delete(path)).status).toBe(204);
  expect(await socket.closeCode()).toBe(4001);
  expect((await owner.delete(path)).status).toBe(404);
});
