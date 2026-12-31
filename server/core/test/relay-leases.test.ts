import { expect, test } from "bun:test";
import { relayLeases, relayUsage } from "../src/database/schema.ts";
import type { IceProvider } from "../src/ice/provider.ts";
import { listMachinesWithLeases } from "../src/store/relay-leases.ts";
import { createStoredRelayUsage } from "../src/store/relay-usage.ts";
import { sessionRequest } from "./contract/support/messages.ts";
import { createTestDatabase } from "./support/database.ts";
import { createFakeRoom, createRelayProvider, MACHINE_ID } from "./support/fake-room.ts";

const GRANT = "header.payload.signature";
const MINUTE_MS = 60_000;

const succeed = () => Promise.resolve();
const fail = () => Promise.reject(new Error("not reachable"));

async function startRelay(
  limitSeconds: number | null,
  provider: IceProvider,
  total: number | null = null,
) {
  const database = createTestDatabase();
  const usage =
    limitSeconds === null ? null : createStoredRelayUsage(database, limitSeconds, total);
  const room = createFakeRoom(
    { iceProviders: { cloudflare: provider }, relayUsage: usage },
    database,
  );
  room.clock.advance(Date.parse("2026-12-15T12:00:00Z") - room.clock.now().getTime());
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  const request = sessionRequest(GRANT, "cloudflare");
  await room.deliver(viewer, request);
  host.take();
  const [, answer] = viewer.take();
  const spent = async () => (await database.select().from(relayUsage))[0]?.seconds;
  const leases = () => database.select().from(relayLeases);
  return { ...room, database, host, viewer, request, answer, spent, leases };
}

test("a session is paid minute by minute and cut off when the limit is reached", async () => {
  const { provider, revoked } = createRelayProvider();
  const relay = await startRelay(150, provider);
  const { sessionId, attempt } = relay.request;
  expect(await relay.spent()).toBe(60);
  expect(relay.wakes.at(-1)).toBe(relay.clock.now().getTime() + MINUTE_MS);

  relay.clock.advance(MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.spent()).toBe(120);
  expect(relay.wakes.at(-1)).toBe(relay.clock.now().getTime() + MINUTE_MS);
  expect(relay.viewer.take()).toEqual([]);

  relay.clock.advance(MINUTE_MS);
  relay.host.pongAt = relay.viewer.pongAt = relay.clock.now().getTime();
  await relay.freshRoom().wake(MACHINE_ID);
  expect(relay.viewer.take()).toMatchObject([
    { type: "server.error", code: "relay-limit", sessionId, attempt },
  ]);
  const end = { type: "session.end", sessionId, attempt, code: "route-failed" };
  expect(relay.host.take()).toEqual([end]);
  expect(revoked).toEqual(["user-1"]);
  expect(await relay.leases()).toEqual([]);
  expect(await relay.spent()).toBe(120);
});

test("unused time is given back when the credentials are revoked", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(600, provider);
  relay.clock.advance(20_000);
  await relay.leave(relay.viewer);
  expect(await relay.spent()).toBe(20);
});

test("credentials that cannot be revoked are paid until they expire", async () => {
  const { provider } = createRelayProvider();
  const { issue } = provider;
  const relay = await startRelay(900, { issue, lifetimeSeconds: 600 });
  expect(await relay.spent()).toBe(600);
  relay.clock.advance(20_000);
  await relay.leave(relay.viewer);
  expect(await relay.spent()).toBe(600);
});

test("a late wake-up charges the time in between", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(3600, provider);
  relay.clock.advance(5 * MINUTE_MS);
  relay.viewer.pongAt = relay.clock.now().getTime();
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.spent()).toBe(360);
});

test("a viewer that went silent stops being charged", async () => {
  const { provider, revoked } = createRelayProvider();
  const relay = await startRelay(3600, provider);
  relay.clock.advance(MINUTE_MS);
  await relay.deliver(relay.viewer, "ping");
  await relay.freshRoom().wake(MACHINE_ID);
  relay.clock.advance(MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(relay.viewer.closeCode).toBeNull();
  expect(await relay.spent()).toBe(180);

  relay.clock.advance(MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(relay.viewer.closeCode).toBe(4002);
  expect(revoked).toEqual(["user-1"]);
  expect(await relay.leases()).toEqual([]);
  expect(await relay.spent()).toBe(180);
});

test("a failed provider costs nothing", async () => {
  const relay = await startRelay(600, { issue: fail, revoke: succeed, lifetimeSeconds: 600 });
  expect(relay.answer?.["code"]).toBe("route-unavailable");
  expect(await relay.spent()).toBe(0);
  expect(await relay.leases()).toEqual([]);
});

test("a failed revocation is retried with growing pauses until it works", async () => {
  const { provider } = createRelayProvider();
  const attempts: number[] = [];
  let broken = true;
  const relay = await startRelay(null, {
    ...provider,
    revoke: () => {
      attempts.push(relay.clock.now().getTime());
      return broken ? Promise.reject(new Error("gone")) : Promise.resolve();
    },
  });
  await relay.leave(relay.viewer);
  for (const pause of [1, 1, 2]) {
    expect(relay.wakes.at(-1)).toBe(relay.clock.now().getTime() + pause * MINUTE_MS);
    relay.clock.advance(pause * MINUTE_MS);
    await relay.freshRoom().wake(MACHINE_ID);
  }
  expect(attempts).toHaveLength(4);
  broken = false;
  relay.clock.advance(4 * MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.leases()).toEqual([]);
});

test("revocation is given up once the credentials have expired", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(null, { ...provider, revoke: fail, lifetimeSeconds: 600 });
  await relay.leave(relay.viewer);
  relay.clock.advance(600_000);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.leases()).toEqual([]);
});

test("a lease left behind by a crash is found and revoked", async () => {
  const { provider, revoked } = createRelayProvider();
  const relay = await startRelay(null, provider);
  relay.crash();
  expect(await listMachinesWithLeases(relay.database)).toEqual([MACHINE_ID]);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(revoked).toEqual([]);
  relay.clock.advance(10 * MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(revoked).toEqual(["user-1"]);
  expect(await listMachinesWithLeases(relay.database)).toEqual([]);
});

test("a database failure while renewing is retried", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(600, provider);
  relay.clock.advance(MINUTE_MS);
  await relay.database.run("ALTER TABLE relay_leases RENAME TO hidden");
  await relay.freshRoom().wake(MACHINE_ID);
  expect(relay.logs.at(-1)?.message).toBe("renewing relay leases failed");
  expect(relay.wakes.at(-1)).toBe(relay.clock.now().getTime() + MINUTE_MS);
  await relay.database.run("ALTER TABLE hidden RENAME TO relay_leases");
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.spent()).toBe(120);
});

test("a failed revocation does not refund an outstanding credential", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(600, { ...provider, revoke: fail });
  relay.clock.advance(10_000);
  await relay.leave(relay.viewer);
  expect(await relay.spent()).toBe(60);
  expect(await relay.leases()).toHaveLength(1);
});

test("unused time returns to the same month that paid for it", async () => {
  const database = createTestDatabase();
  const usage = createStoredRelayUsage(database, 600);
  const { provider } = createRelayProvider();
  const room = createFakeRoom(
    { iceProviders: { cloudflare: provider }, relayUsage: usage },
    database,
  );
  room.clock.advance(Date.parse("2026-12-31T23:59:45Z") - room.clock.now().getTime());
  await room.connectHost();
  const viewer = await room.connectViewer();
  await room.deliver(viewer, sessionRequest(GRANT, "cloudflare"));
  room.clock.advance(20000);
  await usage.reserve("account-hash", 100, room.clock.now());
  await room.leave(viewer);
  const rows = await database.select().from(relayUsage).orderBy(relayUsage.month);
  expect(rows.map(({ seconds }) => seconds)).toEqual([20, 100]);
});

test("a shared budget covers a live credential until the provider revokes it", async () => {
  const { provider } = createRelayProvider();
  const short = { ...provider, lifetimeSeconds: 600 };
  const normal = await startRelay(900, short, 1800);
  expect(await normal.spent()).toBe(600);
  normal.clock.advance(22_000);
  await normal.leave(normal.viewer);
  expect(await normal.spent()).toBe(22);
  const failed = await startRelay(900, { ...short, revoke: fail }, 1800);
  failed.clock.advance(22_000);
  await failed.leave(failed.viewer);
  expect(await failed.spent()).toBe(600);
  expect(await failed.leases()).toHaveLength(1);
});

test("even ended leases awaiting revocation still count against the machine limit", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(3600, { ...provider, lifetimeSeconds: 600, revoke: fail }, 7200);
  await relay.leave(relay.viewer);
  for (let i = 1; i <= 4; i += 1) {
    const viewer = await relay.connectViewer();
    await relay.deliver(viewer, sessionRequest(GRANT, "cloudflare"));
    const [, reply] = viewer.take();
    if (i < 4) expect(reply?.["type"]).toBe("session.ice");
    else expect(reply?.["code"]).toBe("relay-limit");
    await relay.leave(viewer);
  }
  expect(await relay.leases()).toHaveLength(4);
  expect(await relay.spent()).toBe(2400);
});

test("late renewal bills time already elapsed even if another minute is refused", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(600, { ...provider, lifetimeSeconds: 600 }, 900);
  relay.clock.advance(13 * MINUTE_MS);
  relay.viewer.pongAt = relay.host.pongAt = relay.clock.now().getTime();
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.spent()).toBe(780);
  expect(await relay.leases()).toEqual([]);
  expect(relay.viewer.take()).toMatchObject([{ code: "relay-limit" }]);
});

test("cleanup after a restart charges outstanding credentials only through expiry", async () => {
  const { provider } = createRelayProvider();
  const relay = await startRelay(1000, { ...provider, lifetimeSeconds: 600 });
  relay.crash();
  relay.clock.advance(2 * 60 * MINUTE_MS);
  await relay.freshRoom().wake(MACHINE_ID);
  expect(await relay.spent()).toBe(600);
  expect(await relay.leases()).toEqual([]);
});

test("a missed wake in the previous month does not spend this month's budget", async () => {
  const database = createTestDatabase();
  const usage = createStoredRelayUsage(database, 600);
  const { provider } = createRelayProvider();
  const room = createFakeRoom(
    { iceProviders: { cloudflare: provider }, relayUsage: usage },
    database,
  );
  room.clock.advance(Date.parse("2026-12-31T23:58:00Z") - room.clock.now().getTime());
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  await room.deliver(viewer, sessionRequest(GRANT, "cloudflare"));
  room.clock.advance(140_000);
  viewer.pongAt = host.pongAt = room.clock.now().getTime();
  await room.freshRoom().wake(MACHINE_ID);
  await room.leave(viewer);
  const rows = await database.select().from(relayUsage).orderBy(relayUsage.month);
  expect(rows.find((row) => row.month === "2027-01")?.seconds).toBe(20);
});

async function startDailyRelay(
  start: string,
  provider: IceProvider,
  limitSeconds: number,
  total: number | null = null,
) {
  const database = createTestDatabase();
  const usage = createStoredRelayUsage(database, limitSeconds, total, "day");
  const room = createFakeRoom(
    { iceProviders: { cloudflare: provider }, relayUsage: usage },
    database,
  );
  room.clock.advance(Date.parse(start) - room.clock.now().getTime());
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  await room.deliver(viewer, sessionRequest(GRANT, "cloudflare"));
  const wake = async (milliseconds: number) => {
    room.clock.advance(milliseconds);
    viewer.pongAt = host.pongAt = room.clock.now().getTime();
    await room.freshRoom().wake(MACHINE_ID);
  };
  const days = async () => {
    const rows = await database.select().from(relayUsage).orderBy(relayUsage.month);
    return Object.fromEntries(rows.map(({ month, seconds }) => [month, seconds]));
  };
  return { ...room, usage, viewer, wake, days };
}

test("a full reservation made before midnight is refunded to the day that paid for it", async () => {
  const { provider } = createRelayProvider();
  const short = { ...provider, lifetimeSeconds: 600 };
  const relay = await startDailyRelay("2026-12-30T23:59:00Z", short, 900, 1800);
  expect(await relay.days()).toEqual({ "2026-12-30": 600 });
  relay.clock.advance(3 * MINUTE_MS);
  await relay.usage.reserve("account-hash", 100, relay.clock.now());
  await relay.leave(relay.viewer);
  expect(await relay.days()).toEqual({ "2026-12-30": 180, "2026-12-31": 100 });
});

test("a failed revocation across midnight keeps the first day's reservation", async () => {
  const { provider } = createRelayProvider();
  const stuck = { ...provider, revoke: fail, lifetimeSeconds: 600 };
  const relay = await startDailyRelay("2026-12-30T23:59:00Z", stuck, 900, 1800);
  relay.clock.advance(3 * MINUTE_MS);
  await relay.leave(relay.viewer);
  expect(await relay.days()).toEqual({ "2026-12-30": 600 });
});

test("renewals after midnight use the new day and refund only that day", async () => {
  const { provider } = createRelayProvider();
  const relay = await startDailyRelay("2026-12-30T23:58:30Z", provider, 120);
  await relay.wake(MINUTE_MS);
  expect(await relay.days()).toEqual({ "2026-12-30": 120 });
  await relay.wake(MINUTE_MS);
  expect(await relay.days()).toEqual({ "2026-12-30": 120, "2026-12-31": 60 });
  relay.clock.advance(20_000);
  await relay.leave(relay.viewer);
  expect(await relay.days()).toEqual({ "2026-12-30": 120, "2026-12-31": 20 });
});

test("a wake missed before midnight charges the new day only from midnight", async () => {
  const { provider } = createRelayProvider();
  const relay = await startDailyRelay("2026-12-30T23:58:00Z", provider, 600);
  await relay.wake(140_000);
  expect(await relay.days()).toEqual({ "2026-12-30": 60, "2026-12-31": 80 });
  await relay.leave(relay.viewer);
  expect(await relay.days()).toEqual({ "2026-12-30": 60, "2026-12-31": 20 });
});
