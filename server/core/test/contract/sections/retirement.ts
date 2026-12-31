import assert from "node:assert/strict";
import {
  generateSigningKey,
  randomId,
  signHostToken,
  signKeyProof,
  signProjectToken,
} from "@opendesk/grants";
import { ClaimPairingResponse, Machine } from "@opendesk/protocol";
import * as v from "valibot";
import { ApiClient, expectBody, expectError } from "../support/client.ts";
import {
  addProject,
  claimPairing,
  createDeviceUser,
  createHost,
  type Host,
  type Issuer,
  openPairing,
  pairHost,
  projectClient,
  requestPairing,
  signUp,
} from "../support/people.ts";
import { openHost, openRoom } from "../support/rooms.ts";
import { type ContractServer, PUBLIC_ORIGIN, type Section } from "../support/server.ts";
import { upgradeStatus } from "../support/socket.ts";

const PATH = "/api/host/retire";
const AUDIENCE = `${PUBLIC_ORIGIN}${PATH}`;

function send(server: ContractServer, token: string | null) {
  const headers = token === null ? {} : { authorization: `Bearer ${token}` };
  return new ApiClient(server).request("POST", PATH, { headers });
}

async function retire(server: ContractServer, host: Host) {
  return send(server, await host.token(AUDIENCE));
}

async function listed({ client }: Issuer): Promise<string[]> {
  const machines = expectBody(await client.get("/api/machines"), 200, v.array(Machine));
  return machines.map(({ id }) => id);
}

export const retirementSection: Section = ({ describe, test }, server) => {
  describe("retiring a computer from its own host", () => {
    test("removes only the registration the host signs for", async () => {
      const issuer = await createDeviceUser(server());
      const old = await pairHost(server(), issuer);
      const current = await pairHost(server(), issuer);
      const { socket } = await openHost(server(), current);

      assert.equal((await retire(server(), old)).status, 204);
      assert.deepEqual(await listed(issuer), [current.machineId]);
      expectError(await retire(server(), old), 404, "not-found");
      const { status } = await upgradeStatus(server(), old.machineId, "host", await old.token());
      assert.equal(status, 404);
      assert.deepEqual(await listed(issuer), [current.machineId]);
      await socket.expectNothingPending();
      await socket.close();
    });

    test("disconnects a host and viewers that are still in the room", async () => {
      const { issuer, machine, host, viewer } = await openRoom(server());
      assert.equal((await retire(server(), machine)).status, 204);
      assert.equal(await host.closeCode(), 4001);
      assert.equal(await viewer.closeCode(), 4001);
      assert.deepEqual(await listed(issuer), []);
    });

    test("refuses every token that was not made for retiring", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      const { key, machineId } = host;
      const hourAgo = new Date(Date.now() - 3_600_000);
      const tokens = [
        null,
        "not-a-token",
        await host.token(),
        await host.token(`${AUDIENCE}/`),
        await host.token(`${PUBLIC_ORIGIN}/api/host`),
        await host.token(`https://elsewhere.example${PATH}`),
        await host.token(AUDIENCE, { now: hourAgo }),
        await signKeyProof(key, AUDIENCE),
        await signProjectToken(key, { aud: AUDIENCE, sub: machineId }),
      ];
      for (const token of tokens) {
        expectError(await send(server(), token), 401, "unauthorized");
      }
      expectError(await issuer.client.post(PATH, {}), 401, "unauthorized");
      assert.deepEqual(await listed(issuer), [machineId]);
    });

    test("cannot be used to connect or to start a pairing", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      const token = await host.token(AUDIENCE);
      const { status } = await upgradeStatus(server(), host.machineId, "host", token);
      assert.equal(status, 401);
      const next = await createHost(server());
      const reply = await requestPairing(next, { token: await next.token(AUDIENCE) });
      expectError(reply, 401, "unauthorized");
    });

    test("needs both the machine and its key to match", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      const other = await pairHost(server(), issuer);
      const claims = { aud: AUDIENCE, mid: host.machineId };
      for (const key of [await generateSigningKey(), other.key, issuer.key]) {
        const reply = await send(server(), await signHostToken(key, claims));
        expectError(reply, 404, "not-found");
      }
      const unknown = await signHostToken(host.key, { ...claims, mid: randomId() });
      expectError(await send(server(), unknown), 404, "not-found");
      assert.deepEqual(await listed(issuer), [host.machineId, other.machineId]);
    });

    test("leaves a newer registration of the same machine alone", async () => {
      const issuer = await createDeviceUser(server());
      const old = await pairHost(server(), issuer);
      const { machineId } = old;
      assert.equal((await issuer.client.delete(`/api/machines/${machineId}`)).status, 204);
      const current = await createHost(server(), machineId);
      const { pairingId } = await openPairing(current);
      expectBody(await claimPairing(current, issuer, pairingId), 200, ClaimPairingResponse);

      expectError(await retire(server(), old), 404, "not-found");
      assert.deepEqual(await listed(issuer), [machineId]);
      assert.equal((await retire(server(), current)).status, 204);
    });

    test("leaves computers of a project to the project", async () => {
      const key = await addProject(await signUp(server()));
      const project = await projectClient(server(), key, "customer-1");
      const host = await pairHost(server(), project);
      expectError(await retire(server(), host), 403, "forbidden");
      assert.deepEqual(await listed(project), [host.machineId]);
    });
  });
};
