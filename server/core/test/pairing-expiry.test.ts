import { expect, test } from "bun:test";
import { createHost, type Host } from "./contract/support/people.ts";
import { createApp } from "../src/app.ts";
import { scryptPasswords } from "../src/auth/passwords.ts";
import { cleanUp } from "../src/cleanup.ts";
import { readConfiguration } from "../src/configuration.ts";
import { pairings, user } from "../src/database/schema.ts";
import { claimMachine } from "../src/store/machines.ts";
import { findOpenPairing } from "../src/store/pairings.ts";
import type { SignalingHub } from "../src/signaling/hub.ts";
import type { LogEntry } from "../src/support/log.ts";
import { contractEnvironment, PUBLIC_ORIGIN } from "./contract/support/server.ts";
import { createTestClock } from "./support/clock.ts";
import { createTestDatabase } from "./support/database.ts";
import { unlimited } from "./support/fake-room.ts";

const LIFETIME_MS = 300_000;
const idleHub: SignalingHub = {
  connect: () => Promise.reject(new Error("no sockets here")),
  onlineMachines: () => Promise.resolve(new Set()),
  endSessions: () => Promise.resolve(),
  disconnectMachine: () => Promise.resolve(),
  disconnectIssuer: () => Promise.resolve(),
};
type Created = { pairingId: string; pollToken: string };

function createHarness() {
  const clock = createTestClock();
  const database = createTestDatabase();
  const logs: LogEntry[] = [];
  const app = createApp({
    configuration: readConfiguration(contractEnvironment),
    database,
    limiter: unlimited,
    clock,
    log: (entry) => logs.push(entry),
    hub: idleHub,
    passwords: scryptPasswords,
    mailer: null,
    clientAddress: () => "192.0.2.1",
    dashboard: () => Promise.resolve(new Response("")),
  });
  const create = async (host: Host, lookup = host.code.lookup) => {
    const body = JSON.stringify({ ...host.pairingRequest, lookup });
    const token = await host.token(PUBLIC_ORIGIN, { now: clock.now() });
    const headers = { authorization: `Bearer ${token}` };
    return app.request("/api/pairings", { method: "POST", headers, body });
  };
  const poll = async ({ pairingId, pollToken }: Created) => {
    const headers = { authorization: `Bearer ${pollToken}` };
    return app.request(`/api/pairings/${pairingId}`, { headers });
  };
  return { clock, database, logs, create, poll };
}

const offline = { baseUrl: "", clientHeaders: () => ({}), stop: () => Promise.resolve() };

test("a pairing expires after five minutes and frees its code", async () => {
  const { clock, database, create, poll } = createHarness();
  const host = await createHost(offline);
  const created = (await (await create(host)).json()) as Created;
  const { lookup } = host.code;
  const isOpen = async () =>
    (await findOpenPairing(database, lookup, clock.now().getTime())) !== null;

  clock.advance(LIFETIME_MS - 1);
  expect((await poll(created)).status).toBe(200);
  expect(await isOpen()).toBe(true);
  const early = await createHost(offline);
  expect((await create(early, lookup)).status).toBe(409);

  clock.advance(1);
  expect((await poll(created)).status).toBe(410);
  expect(await isOpen()).toBe(false);
  const now = clock.now();
  await database
    .insert(user)
    .values({ id: "ada", name: "Ada", email: "a@example.com", createdAt: now, updatedAt: now });
  const claim = {
    pairingId: created.pairingId,
    actor: { kind: "user" as const, userId: "ada" },
    request: { issuerKey: "k", issuerKind: "device" as const, claimProof: "p" },
    now: now.getTime(),
  };
  expect(await claimMachine(database, claim)).toBeNull();
  expect(await claimMachine(database, { ...claim, now: claim.now - 1 })).toBe(host.machineId);
  expect((await create(early, lookup)).status).toBe(201);
});

test("only a hash of the poll token is stored", async () => {
  const { database, create } = createHarness();
  const { pollToken } = (await (await create(await createHost(offline))).json()) as Created;
  const [row] = await database.select().from(pairings);
  expect(row?.pollTokenHash).toMatch(/^[A-Za-z0-9_-]{43}$/);
  expect(JSON.stringify(row)).not.toContain(pollToken);
});

test("cleanup removes old pairings and keeps recent ones", async () => {
  const { clock, database, create } = createHarness();
  await create(await createHost(offline));
  clock.advance(2 * LIFETIME_MS);
  const recent = await createHost(offline);
  await create(recent);
  await cleanUp({ database, hub: idleHub }, clock.now());
  const rows = await database.select({ machineId: pairings.machineId }).from(pairings);
  expect(rows).toEqual([{ machineId: recent.machineId }]);
});

test("a database failure is reported without leaking query parameters", async () => {
  const { database, logs, create, poll } = createHarness();
  const host = await createHost(offline);
  const created = (await (await create(host)).json()) as Created;
  await database.run("DROP TABLE pairings");
  const reply = await poll(created);
  expect(reply.status).toBe(500);
  expect(await reply.json()).toEqual({
    error: { code: "internal", message: "the server failed" },
  });
  expect(logs).toHaveLength(1);
  expect(logs[0]?.level).toBe("error");
  expect(JSON.stringify(logs)).toContain("no such table: pairings");
  expect(JSON.stringify(logs)).not.toContain(created.pairingId);
});
