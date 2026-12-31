import assert from "node:assert/strict";
import { RelayAllowance } from "@opendesk/protocol";
import { ApiClient, expectBody, expectError } from "../support/client.ts";
import { sessionRequest } from "../support/messages.ts";
import {
  addProject,
  createDeviceUser,
  grantFor,
  type Issuer,
  pairHost,
  projectClient,
  signUp,
} from "../support/people.ts";
import { openHost, openViewer } from "../support/rooms.ts";
import type { ContractServer, Section } from "../support/server.ts";
import { openSocket, type SignalingSocket } from "../support/socket.ts";

async function ask(viewer: SignalingSocket, grant: string, route: "coturn" | "direct") {
  viewer.send(sessionRequest(grant, route));
  const reply = JSON.parse(await viewer.nextText()) as { type: string; code?: string };
  return reply.code ?? reply.type;
}

async function askOnce(server: ContractServer, issuer: Issuer) {
  const machine = await pairHost(server, issuer);
  await openHost(server, machine);
  const grant = await grantFor(
    issuer.key,
    machine.machineId,
    issuer.subject ? { subject: issuer.subject } : {},
  );
  const { socket } = await openSocket(server, machine.machineId, "viewer", grant);
  return ask(socket, grant, "coturn");
}

export const totalRelayLimitSection: Section = ({ test }, server) => {
  test("competing accounts cannot overbook the server's relay allowance", async () => {
    const issuers = await Promise.all([createDeviceUser(server()), createDeviceUser(server())]);
    const answers = await Promise.all(issuers.map((issuer) => askOnce(server(), issuer)));
    assert.deepEqual(answers.toSorted(), ["relay-limit", "session.ice"]);
    const third = await createDeviceUser(server());
    const machine = await pairHost(server(), third);
    await openHost(server(), machine);
    const { socket, grant } = await openViewer(server(), machine, third);
    assert.equal(await ask(socket, grant, "coturn"), "relay-limit");
    assert.equal(await ask(socket, grant, "direct"), "session.ice");
  });
};

export const dailyRelayLimitSection: Section = ({ test }, server) => {
  test("reports the UTC day and its reset, and accounts share the daily total", async () => {
    const first = await createDeviceUser(server());
    assert.equal(await askOnce(server(), first), "session.ice");
    const usage = expectBody(await first.client.get("/api/usage"), 200, RelayAllowance);
    const day = usage.day ?? "";
    assert.match(day, /^\d{4}-\d{2}-\d{2}$/);
    assert.equal(usage.month, day.slice(0, 7));
    const reset = Date.parse(`${day}T00:00:00Z`) + 86_400_000;
    assert.equal(usage.resetsAt, new Date(reset).toISOString());
    assert.equal(usage.reservedSeconds, 600);
    assert.equal(usage.limitSeconds, 600);
    assert.equal(await askOnce(server(), await createDeviceUser(server())), "relay-limit");
  });
};

export const relayLimitSection: Section = ({ describe, test }, server) => {
  describe("with a monthly relay limit", () => {
    test("only the signed-in account can read its own UTC relay allowance", async () => {
      const path = "/api/usage";
      expectError(await new ApiClient(server()).get(path), 401, "unauthorized");
      const issuer = await createDeviceUser(server());
      assert.equal(await askOnce(server(), issuer), "session.ice");
      const usage = expectBody(await issuer.client.get(path), 200, RelayAllowance);
      assert.match(usage.month, /^\d{4}-\d{2}$/);
      assert.equal(usage.day, undefined);
      assert.equal(usage.resetsAt, undefined);
      assert.equal(usage.reservedSeconds, 600);
      assert.equal(usage.limitSeconds, 900);
      const other = await signUp(server());
      assert.equal(expectBody(await other.get(path), 200, RelayAllowance).reservedSeconds, 0);
      const project = await projectClient(server(), await addProject(issuer.client), "user");
      expectError(await project.client.get(path), 401, "unauthorized");
    });

    test("reserves the time of a credential before handing it out", async () => {
      const issuer = await createDeviceUser(server());
      const machine = await pairHost(server(), issuer);
      await openHost(server(), machine);
      const viewers = await Promise.all([1, 2, 3].map(() => openViewer(server(), machine, issuer)));
      const answers = await Promise.all(
        viewers.map(({ socket, grant }) => ask(socket, grant, "coturn")),
      );
      assert.deepEqual(answers.toSorted(), ["relay-limit", "relay-limit", "session.ice"]);

      await Promise.all(viewers.map(({ socket }) => socket.close()));
      const { socket, grant } = await openViewer(server(), machine, issuer);
      assert.equal(await ask(socket, grant, "coturn"), "relay-limit");
      assert.equal(await ask(socket, grant, "direct"), "session.ice");
    });

    test("charges the project's owner, whatever user the project names", async () => {
      const owner = await signUp(server());
      const [first, second] = [await addProject(owner), await addProject(owner)];
      const clients = await Promise.all([
        projectClient(server(), first, "customer-1"),
        projectClient(server(), first, "customer-2"),
        projectClient(server(), second, "customer-3"),
      ]);
      const answers: string[] = [];
      for (const client of clients) {
        answers.push(await askOnce(server(), client));
      }
      assert.deepEqual(answers, ["session.ice", "relay-limit", "relay-limit"]);
      assert.equal(await askOnce(server(), await createDeviceUser(server())), "session.ice");
    });
  });
};
