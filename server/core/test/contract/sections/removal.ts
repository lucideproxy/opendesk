import assert from "node:assert/strict";
import { setTimeout as delay } from "node:timers/promises";
import { Device } from "@opendesk/protocol";
import * as v from "valibot";
import {
  addBrowser,
  addProject,
  createDeviceUser,
  grantFor,
  type Issuer,
  pairHost,
  projectClient,
  proofOf,
  signInElsewhere,
  signUp,
} from "../support/people.ts";
import { expectBody, expectError } from "../support/client.ts";
import { sessionRequest } from "../support/messages.ts";
import type { Section } from "../support/server.ts";
import { openHost, openRoom, openViewer } from "../support/rooms.ts";
import { SignalingSocket, upgradeStatus } from "../support/socket.ts";

const RACE_DELAYS_MS = [0, 0, 1, 1, 2, 3, 5, 8];

async function removeDevice(issuer: Issuer, client = issuer.client): Promise<void> {
  const reply = await client.delete(`/api/devices/${issuer.key.publicKey}`);
  assert.equal(reply.status, 204, JSON.stringify(reply.body));
}

export const removalSection: Section = ({ describe, test }, server) => {
  describe("removing access", () => {
    test("tells every connected host and disconnects only the removed device", async () => {
      const { issuer: removed, machine, host, viewer } = await openRoom(server());
      const kept = await addBrowser(server(), removed.client);
      const { socket: other } = await openHost(server(), await pairHost(server(), removed));
      const { socket: keptViewer } = await openViewer(server(), machine, kept);

      await removeDevice(removed);
      for (const socket of [host, other]) {
        assert.equal((await socket.next("server.revoked")).issuer, removed.key.publicKey);
        await socket.expectNothingPending();
      }
      assert.equal(await viewer.closeCode(), 4001);
      await keptViewer.expectNothingPending();
    });

    test("signs the removed browser out until it signs in again", async () => {
      const removed = await createDeviceUser(server());
      const other = await addBrowser(server(), removed.client);
      const { machineId } = await pairHost(server(), removed);
      const path = `/api/devices/${removed.key.publicKey}`;
      assert.equal((await other.client.delete(path)).status, 204);
      expectError(await removed.client.get("/api/machines"), 401, "unauthorized");
      const body = { proof: await proofOf(removed.key), label: "Laptop" };
      expectError(await removed.client.post("/api/devices", body), 401, "unauthorized");
      const enter = async () =>
        upgradeStatus(server(), machineId, "viewer", await grantFor(removed.key, machineId));
      assert.equal((await enter()).status, 403);

      const again = await signInElsewhere(server(), other.client);
      assert.equal((await again.post("/api/devices", body)).status, 201);
      assert.equal((await enter()).status, 101);
    });

    test("takes a browser's access away when it signs out", async () => {
      const { issuer, machine, host, viewer } = await openRoom(server());
      const kept = await addBrowser(server(), issuer.client);
      const { socket: keptViewer } = await openViewer(server(), machine, kept);
      assert.equal((await issuer.client.post("/api/auth/sign-out", {})).status, 200);

      assert.equal((await host.next("server.revoked")).issuer, issuer.key.publicKey);
      assert.equal(await viewer.closeCode(), 4001);
      await keptViewer.expectNothingPending();
      const listed = expectBody(await kept.client.get("/api/devices"), 200, v.array(Device));
      assert.deepEqual(
        listed.map(({ key }) => key),
        [kept.key.publicKey],
      );
    });

    test("closes the host with 4001 when its machine or project is removed", async () => {
      const { issuer, machine, host } = await openRoom(server());
      const owner = await signUp(server());
      const key = await addProject(owner);
      const embedded = await pairHost(server(), await projectClient(server(), key, "customer-1"));
      const { socket: embeddedHost, ready } = await openHost(server(), embedded);
      assert.deepEqual(ready.issuers, [key.publicKey]);

      const path = `/api/machines/${machine.machineId}`;
      assert.equal((await issuer.client.delete(path)).status, 204);
      assert.equal((await owner.delete(`/api/projects/${key.publicKey}`)).status, 204);
      assert.deepEqual(
        await Promise.all([host.closeCode(), embeddedHost.closeCode()]),
        [4001, 4001],
      );
    });

    test("ends running sessions without removing anyone", async () => {
      const { issuer, machine, host, viewer, grant } = await openRoom(server());
      const path = `/api/machines/${machine.machineId}/sessions`;
      viewer.send(sessionRequest(grant, "coturn"));
      await viewer.next("session.ice");
      await host.next("session.request");
      const stranger = await signUp(server());
      expectError(await stranger.delete(path), 404, "not-found");
      await host.expectNothingPending();

      assert.equal((await issuer.client.delete(path)).status, 204);
      await host.next("server.disconnect");
      await host.expectNothingPending();
      assert.equal(await viewer.closeCode(), 4001);

      const { socket: again, ready } = await openViewer(server(), machine, issuer);
      assert.equal(ready.hostOnline, true);
      await Promise.all([again.close(), host.close()]);
      assert.equal((await issuer.client.delete(path)).status, 204);
      const { ready: hostReady } = await openHost(server(), machine);
      assert.deepEqual(hostReady.issuers, [issuer.key.publicKey]);
    });

    test("lets a project end sessions for its own user's machine only", async () => {
      const key = await addProject(await signUp(server()));
      const first = await projectClient(server(), key, "customer-1");
      const second = await projectClient(server(), key, "customer-2");
      const machine = await pairHost(server(), first);
      const { socket: host } = await openHost(server(), machine);
      const path = `/api/machines/${machine.machineId}/sessions`;
      expectError(await second.client.delete(path), 404, "not-found");
      await host.expectNothingPending();
      assert.equal((await first.client.delete(path)).status, 204);
      await host.next("server.disconnect");
    });

    test("leaves a device out of the list when it was removed while the host was offline", async () => {
      const removed = await createDeviceUser(server());
      const machine = await pairHost(server(), removed);
      const kept = await addBrowser(server(), removed.client);
      const before = await openHost(server(), machine);
      const both = [removed.key.publicKey, kept.key.publicKey].toSorted();
      assert.deepEqual(before.ready.issuers?.toSorted(), both);
      await before.socket.close();

      await removeDevice(removed);
      const after = await openHost(server(), machine);
      assert.deepEqual(after.ready.issuers, [kept.key.publicKey]);
      await after.socket.expectNothingPending();
    });

    test("never loses a device removal that happens while the host joins", async () => {
      const rounds = await Promise.all(
        RACE_DELAYS_MS.map(async (wait) => {
          const issuer = await createDeviceUser(server());
          const machine = await pairHost(server(), issuer);
          return { wait, issuer, machine };
        }),
      );
      await Promise.all(
        rounds.map(async ({ wait, issuer, machine }) => {
          const removal = delay(wait).then(() => removeDevice(issuer));
          const [{ socket, ready }] = await Promise.all([openHost(server(), machine), removal]);
          assert.ok(ready.issuers);
          if (ready.issuers.includes(issuer.key.publicKey)) {
            assert.equal((await socket.next("server.revoked")).issuer, issuer.key.publicKey);
          }
        }),
      );
    });

    test("never lets a viewer or host in whose access is removed while it joins", async () => {
      const rounds = await Promise.all(
        RACE_DELAYS_MS.map(async (wait) => {
          const issuer = await createDeviceUser(server());
          const { machineId } = await pairHost(server(), issuer);
          const doomed = await pairHost(server(), issuer);
          const grant = await grantFor(issuer.key, machineId);
          const other = await signInElsewhere(server(), issuer.client);
          return { wait, issuer, other, machineId, grant, doomed, token: await doomed.token() };
        }),
      );
      await Promise.all(
        rounds.map(async ({ wait, issuer, other, machineId, grant, doomed, token }) => {
          const viewer = new SignalingSocket(server(), machineId, "viewer", grant);
          const host = new SignalingSocket(server(), doomed.machineId, "host", token);
          await delay(wait);
          await Promise.all([
            removeDevice(issuer, other),
            other.delete(`/api/machines/${doomed.machineId}`),
          ]);
          await Promise.all([viewer.closeCode(), host.closeCode()]);
        }),
      );
    });
  });
};
