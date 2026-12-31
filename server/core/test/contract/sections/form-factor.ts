import assert from "node:assert/strict";
import { generateSigningKey, signHostToken } from "@opendesk/grants";
import { FORM_FACTOR_HEADER, Machine } from "@opendesk/protocol";
import * as v from "valibot";
import { expectBody } from "../support/client.ts";
import { createDeviceUser, grantFor, type Host, type Issuer, pairHost } from "../support/people.ts";
import { openHost } from "../support/rooms.ts";
import { type ContractServer, PUBLIC_ORIGIN, type Section } from "../support/server.ts";
import { openSocket, upgradeStatus } from "../support/socket.ts";

const WAIT_MS = 5000;

async function readMachine({ client }: Issuer): Promise<Machine> {
  const [machine] = expectBody(await client.get("/api/machines"), 200, v.array(Machine));
  assert.ok(machine);
  return machine;
}

async function visit(server: ContractServer, issuer: Issuer, host: Host, formFactor?: string) {
  const headers = formFactor === undefined ? {} : { [FORM_FACTOR_HEADER]: formFactor };
  const before = Date.now();
  const { socket } = await openHost(server, host, headers);
  const deadline = before + WAIT_MS;
  while (((await readMachine(issuer)).lastSeenAt ?? 0) < before) {
    assert.ok(Date.now() < deadline, "the host was never recorded");
  }
  const online = await readMachine(issuer);
  assert.equal(online.online, true);
  await socket.close();
  while ((await readMachine(issuer)).online) assert.ok(Date.now() < deadline, "still online");
  return { online, offline: await readMachine(issuer) };
}

export const formFactorSection: Section = ({ describe, test }, server) => {
  describe("form factors", () => {
    test("lists what an admitted host reports and keeps it", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      assert.equal("formFactor" in (await readMachine(issuer)), false);

      const first = await visit(server(), issuer, host, "laptop");
      assert.equal(first.online.formFactor, "laptop");
      assert.equal(first.offline.formFactor, "laptop");

      for (const legacyOrMalformed of [undefined, "", "tower", "Laptop", "mini, studio"]) {
        const { online, offline } = await visit(server(), issuer, host, legacyOrMalformed);
        assert.equal(online.formFactor, "laptop");
        assert.equal(offline.formFactor, "laptop");
      }

      const body = { name: "Office" };
      const path = `/api/machines/${host.machineId}`;
      const renamed = expectBody(
        await issuer.client.request("PATCH", path, { body }),
        200,
        Machine,
      );
      assert.equal(renamed.name, "Office");
      assert.equal(renamed.formFactor, "laptop");

      const changed = await visit(server(), issuer, host, "all-in-one");
      assert.equal(changed.offline.formFactor, "all-in-one");
    });

    test("admits hosts that report nothing usable and lists them without the field", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      for (const formFactor of [undefined, "tower"]) {
        const { online, offline } = await visit(server(), issuer, host, formFactor);
        assert.equal("formFactor" in online, false);
        assert.equal("formFactor" in offline, false);
      }
    });

    test("ignores the header from viewers and refused hosts", async () => {
      const issuer = await createDeviceUser(server());
      const host = await pairHost(server(), issuer);
      const { machineId } = host;
      const headers = { [FORM_FACTOR_HEADER]: "studio" };
      const grant = await grantFor(issuer.key, machineId);
      const { socket } = await openSocket(server(), machineId, "viewer", grant, headers);
      await socket.expectNothingPending();
      await socket.close();

      const claims = { aud: PUBLIC_ORIGIN, mid: machineId };
      const forged = await signHostToken(await generateSigningKey(), claims);
      const { status } = await upgradeStatus(server(), machineId, "host", forged, headers);
      assert.equal(status, 401);
      assert.equal("formFactor" in (await readMachine(issuer)), false);

      await visit(server(), issuer, host, "mini");
      const again = await openSocket(server(), machineId, "viewer", grant, headers);
      await again.socket.expectNothingPending();
      await again.socket.close();
      assert.equal((await readMachine(issuer)).formFactor, "mini");
    });
  });
};
