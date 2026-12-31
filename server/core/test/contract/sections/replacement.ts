import assert from "node:assert/strict";
import { Machine } from "@opendesk/protocol";
import * as v from "valibot";
import { type ApiClient, expectBody, expectError } from "../support/client.ts";
import {
  addProject,
  createDeviceUser,
  type Host,
  pairHost,
  projectClient,
} from "../support/people.ts";
import { openHost } from "../support/rooms.ts";
import type { Section } from "../support/server.ts";

async function replacement(client: ApiClient, previous: Host, current: Host) {
  const session = v.object({ user: v.object({ id: v.string() }) });
  const { user } = expectBody(await client.get("/api/auth/get-session"), 200, session);
  return {
    expectedUserId: user.id,
    previous: {
      id: previous.machineId,
      hostKey: previous.key.publicKey,
      name: previous.identity.name,
      lastSeenAt: null,
    },
    hostKey: current.key.publicKey,
  };
}

async function list(client: ApiClient) {
  return expectBody(await client.get("/api/machines"), 200, v.array(Machine));
}

export const replacementSection: Section = ({ describe, test }, server) => {
  describe("replacing an offline computer", () => {
    test("requires the new host to actually connect and removes only the old registration", async () => {
      const issuer = await createDeviceUser(server());
      const { client } = issuer;
      const old = await pairHost(server(), issuer);
      const current = await pairHost(server(), issuer);
      const body = await replacement(client, old, current);
      const path = `/api/machines/${current.machineId}/replace`;
      assert.equal((await client.post(path, body)).status, 202);
      assert.equal((await list(client)).length, 2);
      const { socket } = await openHost(server(), current);
      const deadline = Date.now() + 5000;
      while (!(await list(client)).some((machine) => machine.online && machine.lastSeenAt !== null))
        assert.ok(Date.now() < deadline);
      expectError(
        await client.post(path, { ...body, expectedUserId: "changed-account" }),
        401,
        "unauthorized",
      );
      expectError(
        await client.post(path, { ...body, previous: { ...body.previous, id: current.machineId } }),
        400,
        "bad-request",
      );
      expectError(
        await client.post(path, { ...body, hostKey: old.key.publicKey }),
        409,
        "conflict",
      );
      expectError(
        await client.post(path, { ...body, previous: { ...body.previous, name: "stale" } }),
        409,
        "conflict",
      );
      assert.equal((await client.post(path, body)).status, 200);
      const machines = await list(client);
      assert.equal(machines.length, 1);
      assert.equal(machines[0]?.id, current.machineId);
      assert.equal(machines[0].hostKey, current.key.publicKey);
      assert.equal(machines[0].online, true);
      await socket.close();
    });
    test("refuses other accounts, projects, live and newly reconnected machines", async () => {
      const issuer = await createDeviceUser(server());
      const { client } = issuer;
      const old = await pairHost(server(), issuer);
      const current = await pairHost(server(), issuer);
      const body = await replacement(client, old, current);
      const path = `/api/machines/${current.machineId}/replace`;
      const other = await createDeviceUser(server());
      const foreign = await pairHost(server(), other);
      expectError(
        await client.post(path, await replacement(client, foreign, current)),
        404,
        "not-found",
      );
      expectError(
        await other.client.post(path, await replacement(other.client, foreign, current)),
        404,
        "not-found",
      );
      const project = await projectClient(server(), await addProject(client), "demo");
      expectError(await project.client.post(path, body), 403, "forbidden");
      const { socket } = await openHost(server(), old);
      const next = await openHost(server(), current);
      const deadline = Date.now() + 5000;
      let machines = await list(client);
      while (machines.some((machine) => machine.lastSeenAt === null)) {
        assert.ok(Date.now() < deadline);
        machines = await list(client);
      }
      const previous = machines.find((machine) => machine.id === old.machineId);
      assert.ok(previous?.online);
      expectError(await client.post(path, { ...body, previous }), 409, "conflict");
      await socket.close();
      expectError(await client.post(path, body), 409, "conflict");
      assert.equal((await list(client)).length, 2);
      await next.socket.close();
    });
  });
};
