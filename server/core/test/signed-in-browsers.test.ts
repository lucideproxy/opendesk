import { expect, test } from "bun:test";
import { cleanUp } from "../src/cleanup.ts";
import * as schema from "../src/database/schema.ts";
import { findSignedInBrowser, listDevices, saveDevice } from "../src/store/devices.ts";
import { listMachineIssuers } from "../src/store/issuers.ts";
import { sessionRequest } from "./contract/support/messages.ts";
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

test("cleaning up forgets browsers whose sign-in has expired", async () => {
  const { database, signIn, register } = await createAccount();
  await signIn("short", 1);
  await signIn("long", 24);
  await register("phone", "short");
  await register("laptop", "long");
  await cleanUp(database, LATER);
  const left = await database.select({ key: schema.devices.key }).from(schema.devices);
  expect(left).toEqual([{ key: "laptop" }]);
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
