import { expect, mock, test } from "bun:test";
import { generateSigningKey, signGrant } from "@opendesk/grants";
import { removeAccessOfSession, signOutBrowser } from "../src/auth/browser-access.ts";
import { cleanUp } from "../src/cleanup.ts";
import * as schema from "../src/database/schema.ts";
import { admit, confirmGrant } from "../src/signaling/admission.ts";
import { findSignedInBrowser, listDevices, saveDevice } from "../src/store/devices.ts";
import { listMachineIssuers } from "../src/store/issuers.ts";
import { sessionRequest } from "./contract/support/messages.ts";
import { createTestClock } from "./support/clock.ts";
import { createTestDatabase } from "./support/database.ts";
import { BROWSER, createFakeRoom, createRelayProvider } from "./support/fake-room.ts";

const HOUR_MS = 3_600_000;
const NOW = new Date("2030-01-01T12:00:00Z");
const LATER = new Date(NOW.getTime() + 2 * HOUR_MS);
const USER = "ada";
const MACHINE = "machine_0123456789AB";

async function createAccount() {
  const database = createTestDatabase();
  const times = { createdAt: NOW, updatedAt: NOW };
  await database
    .insert(schema.user)
    .values({ id: USER, name: "Ada", email: "ada@example.com", ...times });
  await database.insert(schema.machines).values({
    id: MACHINE,
    name: "Studio Mac",
    platform: "macos",
    hostKey: "host",
    ownerId: USER,
    pairingId: "pairing",
    issuerKey: "phone",
    issuerKind: "device",
    claimProof: "proof",
    createdAt: NOW.getTime(),
  });
  const signIn = async (id: string, hours: number) => {
    const expiresAt = new Date(NOW.getTime() + hours * HOUR_MS);
    await database
      .insert(schema.session)
      .values({ id, token: id, userId: USER, expiresAt, ...times });
  };
  const register = (key: string, sessionId: string) =>
    saveDevice(database, { key, label: key, sessionId, createdAt: NOW.getTime() });
  return { database, signIn, register };
}

test("a browser has access for as long as its sign-in lasts", async () => {
  const { database, signIn, register } = await createAccount();
  await signIn("short", 1);
  await signIn("long", 24);
  await register("phone", "short");
  await register("laptop", "long");
  expect((await listMachineIssuers(database, MACHINE, NOW))?.toSorted()).toEqual([
    "laptop",
    "phone",
  ]);
  const phone = { userId: USER, key: "phone" };
  expect(await findSignedInBrowser(database, phone, NOW)).toEqual({
    key: "phone",
    label: "phone",
    signedInAt: NOW.getTime(),
  });

  expect(await listMachineIssuers(database, MACHINE, LATER)).toEqual(["laptop"]);
  expect(await findSignedInBrowser(database, phone, LATER)).toBeNull();
  expect((await listDevices(database, USER, LATER)).map(({ key }) => key)).toEqual(["laptop"]);

  await signIn("again", 24);
  await register("phone", "again");
  expect(await findSignedInBrowser(database, phone, LATER)).not.toBeNull();
});

test("a sign-in that has ended can't register a browser", async () => {
  const { database, register } = await createAccount();
  expect(await register("phone", "ended")).toBeNull();
  expect(await listMachineIssuers(database, MACHINE, NOW)).toEqual([]);
});

test("cleaning up tells the machines which sign-ins have expired", async () => {
  const { database, signIn, register } = await createAccount();
  await signIn("short", 1);
  await signIn("long", 24);
  await register("phone", "short");
  await register("laptop", "long");
  await database.insert(schema.devices).values({
    userId: USER,
    key: "from before",
    label: "Old browser",
    createdAt: NOW.getTime(),
  });
  const keysLeft = async () =>
    (await database.select({ key: schema.devices.key }).from(schema.devices))
      .map(({ key }) => key)
      .toSorted();

  const unreachable = { disconnectIssuer: () => Promise.reject(new Error("unreachable")) };
  await expect(cleanUp({ database, hub: unreachable }, LATER)).rejects.toThrow();
  expect(await keysLeft()).toEqual(["from before", "laptop", "phone"]);

  const disconnectIssuer = mock((_machineId: string, _issuer: string) => Promise.resolve());
  await cleanUp({ database, hub: { disconnectIssuer } }, LATER);
  expect(disconnectIssuer.mock.calls).toEqual([[MACHINE, "phone"]]);
  expect(await keysLeft()).toEqual(["from before", "laptop"]);
});

function hubFailingOnce() {
  let failures = 1;
  return {
    disconnectIssuer: mock((_machineId: string, _issuer: string) => {
      failures -= 1;
      return failures < 0 ? Promise.resolve() : Promise.reject(new Error("unreachable"));
    }),
  };
}

test("cleaning up tells the machines about a sign-out that didn't reach them", async () => {
  const { database, signIn, register } = await createAccount();
  await signIn("long", 24);
  await register("phone", "long");
  await database.delete(schema.session);
  const services = { database, hub: hubFailingOnce() };
  await expect(removeAccessOfSession(services, { id: "long", userId: USER })).rejects.toThrow();
  await cleanUp(services, NOW);
  expect(services.hub.disconnectIssuer.mock.calls).toEqual([
    [MACHINE, "phone"],
    [MACHINE, "phone"],
  ]);
  expect(await database.select().from(schema.devices)).toEqual([]);
});

test("removing a browser can be repeated when a machine wasn't reached", async () => {
  const { database, signIn, register } = await createAccount();
  await signIn("long", 24);
  await register("phone", "long");
  const services = { database, hub: hubFailingOnce() };
  const phone = { userId: USER, key: "phone" };
  await expect(signOutBrowser(services, phone)).rejects.toThrow();
  expect(await findSignedInBrowser(database, phone, NOW)).toBeNull();
  expect(await signOutBrowser(services, phone)).toBe(true);
  expect(services.hub.disconnectIssuer).toHaveBeenCalledTimes(2);
  expect(await database.select().from(schema.devices)).toEqual([]);
  expect(await signOutBrowser(services, phone)).toBe(false);
});

test("an open connection can't start sessions once its sign-in has expired", async () => {
  const { database, signIn, register } = await createAccount();
  const key = await generateSigningKey();
  await signIn("short", 1);
  await register(key.publicKey, "short");
  const clock = createTestClock(NOW.getTime());
  const services = { database, clock, publicOrigin: "https://opendesk.example" };
  const grantNow = async (sub = USER) => {
    const claims = { sub, aud: MACHINE, vk: key.publicKey, perm: ["view" as const] };
    return signGrant(key, claims, { now: clock.now() });
  };
  const token = await grantNow();
  const viewer = await admit(services, { machineId: MACHINE, role: "viewer", token });
  if (viewer.role !== "viewer") throw new Error("not a viewer");
  const browser = { key: key.publicKey, label: key.publicKey, signedInAt: NOW.getTime() };
  expect(await confirmGrant(services, viewer, token)).toEqual({ browser });

  clock.advance(HOUR_MS / 2);
  expect(await confirmGrant(services, viewer, token)).toBeNull();
  expect(await confirmGrant(services, viewer, await grantNow())).toEqual({ browser });
  clock.advance(HOUR_MS);
  expect(await confirmGrant(services, viewer, await grantNow())).toBeNull();
});

test("the host hears which signed-in browser is asking", async () => {
  const { provider } = createRelayProvider();
  const room = createFakeRoom({ iceProviders: { cloudflare: provider } });
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  host.take();
  await room.deliver(viewer, sessionRequest("header.payload.signature", "cloudflare"));
  expect(host.take()).toMatchObject([{ type: "session.request", browser: BROWSER }]);
});
