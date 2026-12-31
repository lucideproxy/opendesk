import assert from "node:assert/strict";
import { generateSigningKey, randomId, signHostToken } from "@opendesk/grants";
import {
  addBrowser,
  addDevice,
  addProject,
  createDeviceUser,
  grantFor,
  pairHost,
  projectClient,
  signUp,
} from "../support/people.ts";
import { PUBLIC_ORIGIN, type Section } from "../support/server.ts";
import { upgradeStatus } from "../support/socket.ts";

const TEN_MINUTES_MS = 600_000;

export const admissionSection: Section = ({ describe, test }, server) => {
  describe("signaling admission", () => {
    test("accepts the host and trusted issuers with one subprotocol", async () => {
      const owner = await createDeviceUser(server());
      const { machineId, token } = await pairHost(server(), owner);
      const second = await addBrowser(server(), owner.client);
      const accepted = { status: 101, protocol: "opendesk.v1" };
      const hosted = await upgradeStatus(server(), machineId, "host", await token());
      assert.deepEqual(hosted, accepted);
      for (const { key } of [owner, second]) {
        const grant = await grantFor(key, machineId);
        assert.deepEqual(await upgradeStatus(server(), machineId, "viewer", grant), accepted);
      }
    });

    test("refuses host tokens for another key, origin, machine or time", async () => {
      const host = await pairHost(server(), await createDeviceUser(server()));
      const { machineId, key } = host;
      const expired = { now: new Date(Date.now() - TEN_MINUTES_MS) };
      const claims = { aud: PUBLIC_ORIGIN, mid: machineId };
      const tokens = [
        await signHostToken(await generateSigningKey(), claims),
        await signHostToken(key, { aud: PUBLIC_ORIGIN, mid: randomId() }),
        await host.token("https://other.example"),
        await host.token(PUBLIC_ORIGIN, expired),
      ];
      for (const token of tokens) {
        assert.equal((await upgradeStatus(server(), machineId, "host", token)).status, 401);
      }
    });

    test("refuses grants that are expired, misdirected or from a stranger", async () => {
      const owner = await createDeviceUser(server());
      const stranger = await createDeviceUser(server());
      const { machineId, token } = await pairHost(server(), owner);
      const expired = { now: new Date(Date.now() - TEN_MINUTES_MS) };
      const attempts: [number, string][] = [
        [401, await grantFor(owner.key, machineId, expired)],
        [401, await grantFor(owner.key, randomId())],
        [401, await token()],
        [403, await grantFor(stranger.key, machineId)],
        [403, await grantFor(await addProject(owner.client), machineId)],
      ];
      for (const [status, grant] of attempts) {
        assert.equal((await upgradeStatus(server(), machineId, "viewer", grant)).status, status);
      }
    });

    test("only trusts the owning project on a project machine", async () => {
      const owner = await signUp(server());
      const key = await addProject(owner);
      const { machineId } = await pairHost(server(), await projectClient(server(), key, "c-1"));
      const other = await grantFor(key, machineId, { subject: "c-2" });
      assert.equal((await upgradeStatus(server(), machineId, "viewer", other)).status, 403);
      const own = await grantFor(key, machineId, { subject: "c-1" });
      assert.equal((await upgradeStatus(server(), machineId, "viewer", own)).status, 101);
      const device = await addDevice(owner);
      for (const issuer of [device.key, await addProject(owner)]) {
        const grant = await grantFor(issuer, machineId);
        assert.equal((await upgradeStatus(server(), machineId, "viewer", grant)).status, 403);
      }
    });

    test("refuses missing tokens, unknown roles and unknown machines", async () => {
      const { machineId, token } = await pairHost(server(), await createDeviceUser(server()));
      assert.equal((await upgradeStatus(server(), machineId, "host", null)).status, 401);
      assert.equal((await upgradeStatus(server(), machineId, "admin", await token())).status, 400);
      assert.equal((await upgradeStatus(server(), randomId(), "host", await token())).status, 404);
    });
  });
};
