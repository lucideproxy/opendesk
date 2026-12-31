import assert from "node:assert/strict";
import { proveClaim, signHostToken, verifyClaimProof, verifyHostProof } from "@opendesk/grants";
import {
  ClaimPairingResponse,
  LookupPairingResponse,
  Machine,
  PairingStatus,
} from "@opendesk/protocol";
import * as v from "valibot";
import { ApiClient, expectBody, expectError, type Reply } from "../support/client.ts";
import {
  addDevice,
  addProject,
  claimPairing,
  createDeviceUser,
  createHost,
  type Host,
  openPairing,
  pairHost,
  projectClient,
  proofOf,
  requestPairing,
  signUp,
} from "../support/people.ts";
import { PUBLIC_ORIGIN, type Section } from "../support/server.ts";
import { upgradeStatus } from "../support/socket.ts";

function poll(host: Host, pairingId: string, pollToken: string): Promise<Reply> {
  const headers = { authorization: `Bearer ${pollToken}` };
  return host.client.get(`/api/pairings/${pairingId}`, { headers });
}

function claimsOf(host: Host) {
  return { aud: PUBLIC_ORIGIN, mid: host.machineId };
}

export const pairingSection: Section = ({ describe, test }, server) => {
  describe("pairing", () => {
    test("a different account cannot register or approve on behalf of the displayed user", async () => {
      const { client, key, kind } = await createDeviceUser(server());
      const host = await createHost(server());
      const { pairingId, pollToken } = await openPairing(host);
      const expectedUserId = "another-account";
      const device = { proof: await proofOf(key), label: "Reassigned" };
      const before = (await client.get("/api/devices")).body;
      expectError(
        await client.post("/api/devices", { expectedUserId, device }),
        401,
        "unauthorized",
      );
      assert.deepEqual((await client.get("/api/devices")).body, before);
      expectError(
        await client.post("/api/pairings/lookup", { expectedUserId, lookup: host.code.lookup }),
        401,
        "unauthorized",
      );
      const issuer = { issuerKey: key.publicKey, issuerKind: kind };
      const claimProof = await proveClaim(host.code, { ...host.identity, ...issuer });
      const claim = { ...issuer, claimProof };
      expectError(
        await client.post(`/api/pairings/${pairingId}/claim`, { expectedUserId, claim }),
        401,
        "unauthorized",
      );
      const pending = expectBody(await poll(host, pairingId, pollToken), 200, PairingStatus);
      assert.equal(pending.status, "pending");
    });

    test("carries both proofs between the host and the claimer", async () => {
      const issuer = await createDeviceUser(server());
      const host = await createHost(server());
      const { pairingId, pollToken, expiresAt } = await openPairing(host);
      assert.ok(Math.abs(expiresAt - Date.now() - 300_000) < 30_000);
      const pending = expectBody(await poll(host, pairingId, pollToken), 200, PairingStatus);
      assert.deepEqual(pending, { status: "pending", expiresAt });

      const { lookup } = host.code;
      const found = expectBody(
        await issuer.client.post("/api/pairings/lookup", { lookup }),
        200,
        LookupPairingResponse,
      );
      assert.equal(found.pairingId, pairingId);
      assert.ok(await verifyHostProof(host.code, found, found.hostProof));

      const reply = await claimPairing(host, issuer, pairingId);
      const { machineId } = expectBody(reply, 200, ClaimPairingResponse);
      assert.equal(machineId, host.machineId);

      const claimed = expectBody(await poll(host, pairingId, pollToken), 200, PairingStatus);
      assert.ok(claimed.status === "claimed");
      assert.equal(claimed.issuerKey, issuer.key.publicKey);
      const claim = { ...claimed, hostKey: host.identity.hostKey };
      assert.ok(await verifyClaimProof(host.code, claim, claimed.claimProof));
      assert.equal((await issuer.client.delete("/api/machines/" + machineId)).status, 204);
      expectError(await poll(host, pairingId, pollToken), 404, "not-found");
      expectError(await claimPairing(host, issuer, pairingId), 404, "not-found");
    });

    test("needs the poll token to read a pairing", async () => {
      const host = await createHost(server());
      const { pairingId } = await openPairing(host);
      expectError(await poll(host, pairingId, "A".repeat(43)), 401, "unauthorized");
      expectError(await host.client.get(`/api/pairings/${pairingId}`), 401, "unauthorized");
      expectError(await poll(host, "missing-pairing-1", "A".repeat(43)), 404, "not-found");
    });

    test("needs a signed-in caller to look up or claim", async () => {
      const host = await createHost(server());
      const { pairingId } = await openPairing(host);
      const stranger = new ApiClient(server());
      const { lookup } = host.code;
      const found = await stranger.post("/api/pairings/lookup", { lookup });
      expectError(found, 401, "unauthorized");
      const { key } = await createDeviceUser(server());
      const claimed = await claimPairing(
        host,
        { client: stranger, key, kind: "device" },
        pairingId,
      );
      expectError(claimed, 401, "unauthorized");
    });

    test("lets exactly one of many simultaneous claims win", async () => {
      const host = await createHost(server());
      const issuers = await Promise.all([1, 2, 3, 4].map(() => createDeviceUser(server())));
      const { pairingId } = await openPairing(host);
      const replies = await Promise.all(
        issuers.map((issuer) => claimPairing(host, issuer, pairingId)),
      );
      const statuses = replies.map((reply) => reply.status).toSorted((a, b) => a - b);
      assert.deepEqual(statuses, [200, 409, 409, 409]);
      const lists = await Promise.all(issuers.map(({ client }) => client.get("/api/machines")));
      const owned = lists.flatMap((reply) => expectBody(reply, 200, v.array(Machine)));
      assert.equal(owned.length, 1);
    });

    test("hides a claimed pairing and refuses to reuse it, even after deletion", async () => {
      const issuer = await createDeviceUser(server());
      const host = await createHost(server());
      const { pairingId } = await openPairing(host);
      assert.equal((await claimPairing(host, issuer, pairingId)).status, 200);
      const { lookup } = host.code;
      expectError(await issuer.client.post("/api/pairings/lookup", { lookup }), 404, "not-found");
      expectError(await claimPairing(host, issuer, pairingId), 409, "conflict");
      assert.equal((await issuer.client.delete(`/api/machines/${host.machineId}`)).status, 204);
      expectError(await claimPairing(host, issuer, pairingId), 404, "not-found");
    });

    test("refuses to take over a machine id that exists", async () => {
      const owner = await createDeviceUser(server());
      const attacker = await createDeviceUser(server());
      const host = await createHost(server());
      const early = await createHost(server(), host.machineId);
      const [{ pairingId }, second] = [await openPairing(host), await openPairing(early)];
      assert.equal((await claimPairing(host, owner, pairingId)).status, 200);
      expectError(await claimPairing(early, attacker, second.pairingId), 409, "conflict");
      const late = await createHost(server(), host.machineId);
      expectError(await requestPairing(late), 409, "conflict");
      const machines = expectBody(await owner.client.get("/api/machines"), 200, v.array(Machine));
      assert.equal(machines[0]?.hostKey, host.identity.hostKey);
    });

    test("only lets the computer itself register its machine id", async () => {
      const host = await createHost(server());
      const forged = await createHost(server(), host.machineId);
      const other = await createHost(server());
      const refused = [
        null,
        "not-a-token",
        await forged.token(),
        await signHostToken(host.key, { aud: PUBLIC_ORIGIN, mid: other.machineId }),
        await host.token("https://other.example"),
        await host.token(PUBLIC_ORIGIN, { now: new Date(Date.now() - 600_000) }),
      ];
      for (const token of refused) {
        expectError(await requestPairing(host, { token }), 401, "unauthorized");
      }
      assert.equal((await requestPairing(host)).status, 201);
    });

    test("never lets a removed key bring a machine back without its computer", async () => {
      const owner = await signUp(server());
      const key = await addProject(owner);
      const host = await pairHost(server(), await projectClient(server(), key, "customer-1"));
      assert.equal((await owner.delete(`/api/projects/${key.publicKey}`)).status, 204);

      const attacker = await signUp(server());
      const body = { proof: await proofOf(key), name: "Again" };
      assert.equal((await attacker.post("/api/projects", body)).status, 201);
      const { lookup } = (await createHost(server())).code;
      const junk = { lookup, hostProof: "A".repeat(43) };
      for (const token of [null, await signHostToken(key, claimsOf(host))]) {
        expectError(await requestPairing(host, { body: junk, token }), 401, "unauthorized");
      }
      const reconnect = await upgradeStatus(server(), host.machineId, "host", await host.token());
      assert.equal(reconnect.status, 404);
    });

    test("only accepts an issuer key that belongs to the caller", async () => {
      const issuer = await createDeviceUser(server());
      const other = await createDeviceUser(server());
      const projectKey = await addProject(issuer.client);
      const host = await createHost(server());
      const { pairingId } = await openPairing(host);
      const borrowed = { ...issuer, key: other.key };
      expectError(await claimPairing(host, borrowed, pairingId), 403, "forbidden");
      const mixed = { client: issuer.client, key: projectKey, kind: "project" as const };
      expectError(await claimPairing(host, mixed, pairingId), 403, "forbidden");
      const project = await projectClient(server(), projectKey, "customer-1");
      const asDevice = { ...project, key: issuer.key, kind: "device" as const };
      expectError(await claimPairing(host, asDevice, pairingId), 403, "forbidden");
    });

    test("refuses a code that is in use and invalid bodies", async () => {
      const host = await createHost(server());
      await openPairing(host);
      const twin = await createHost(server());
      const { lookup } = host.code;
      expectError(await requestPairing(twin, { body: { lookup } }), 409, "conflict");
      const refused = [{ hostKey: "short" }, { padding: "x".repeat(20_000) }];
      for (const body of refused) {
        expectError(await requestPairing(twin, { body }), 400, "bad-request");
      }
    });

    test("limits how often pairings are created and looked up", async () => {
      const host = await createHost(server());
      const caller = await signUp(server());
      const created: number[] = [];
      const lookups: number[] = [];
      for (let count = 0; count < 45 && lookups.at(-1) !== 429; count += 1) {
        const reply = await caller.post("/api/pairings/lookup", { lookup: "ZZZZZ" });
        lookups.push(reply.status);
      }
      for (let count = 0; count < 25 && created.at(-1) !== 429; count += 1) {
        created.push((await host.client.post("/api/pairings", {})).status);
      }
      assert.deepEqual([lookups[0], lookups.at(-1)], [404, 429]);
      assert.deepEqual([created[0], created.at(-1)], [400, 429]);
    });

    test("lets a second device of the owner join without a new pairing", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      const second = await addDevice(issuer.client);
      const machines = expectBody(await second.client.get("/api/machines"), 200, v.array(Machine));
      assert.deepEqual(
        machines.map((machine) => machine.id),
        [host.machineId],
      );
    });
  });
};
