import { expect, test } from "bun:test";
import type { AppEnvironment } from "../src/http/environment.ts";
import { reservedSeconds } from "../src/store/relay-usage.ts";
import {
  refundTogether,
  overdueTogether,
  reserveTogether,
  subjects,
} from "../src/store/relay-reservation.ts";
import { createTestDatabase } from "./support/database.ts";

const day = "2026-12-31";
test("switching logins, refreshing browser state and changing networks cannot individually refresh shared relay time", async () => {
  const db = createTestDatabase();
  const reserve = (account: string, keys: string[], seconds: number, period = day) =>
    reserveTogether(db, subjects(account, keys), period, seconds, 3600, 7200);
  const alice = subjects("alice", ["browser", "network"]);
  expect(await reserve("alice", ["browser", "network"], 3000)).toBe(true);
  expect(await reserve("bob", ["browser", "network2"], 601)).toBe(false);
  expect(await reserve("bob", ["browser2", "network"], 601)).toBe(false);
  expect(await reserve("alice", ["browser2", "network2"], 601)).toBe(false);
  expect(await reservedSeconds(db, "bob", day)).toBe(0);
  expect(await reservedSeconds(db, ":network2", day)).toBe(0);
  expect(await reserve("bob", ["browser2", "network"], 600)).toBe(true);
  expect(await reserve("carol", ["browser3", "network3"], 3600)).toBe(true);
  expect(await reserve("dan", ["browser4", "network4"], 1)).toBe(false);
  await refundTogether(db, alice, day, 60);
  expect(await reserve("bob", ["browser", "network"], 60)).toBe(true);
  await overdueTogether(db, alice, day, 5);
  expect(await reservedSeconds(db, ":network", day)).toBe(3605);
  expect(await reservedSeconds(db, ":browser", day)).toBe(3005);
  expect(await reserve("alice", ["browser", "network"], 3600, "2027-01-01")).toBe(true);
});

test("two accounts competing for the same remaining allowance can spend it only once", async () => {
  const db = createTestDatabase();
  const results = await Promise.all(
    ["a", "b"].map((id) =>
      reserveTogether(db, subjects(id, ["network", "network"]), day, 3600, 3600, null),
    ),
  );
  expect(results.filter(Boolean)).toHaveLength(1);
  expect(await reservedSeconds(db, ":network", day)).toBe(3600);
});

test("the server hashes network and browser separately and does not accept forwarded address overrides", async () => {
  const { Hono } = await import("hono");
  const { addressBucket } = await import("../src/limits/address.ts");
  const { relayGuardKeys } = await import("../src/http/relay-protection.ts");
  const app = new Hono<AppEnvironment>();
  const groups: string[][] = [];
  app.get("/", async (context) => {
    context.set("address", addressBucket(context.req.header("cf-connecting-ip") ?? "unknown"));
    groups.push(await relayGuardKeys(context, "test-only-key"));
    return context.text("ok");
  });
  for (const [address, browser] of [
    ["2001:db8::1", "a"],
    ["2001:db8::2", "b"],
    ["203.0.113.15", "b"],
    ["203.0.113.15", ""],
  ] as const) {
    await app.request("/", {
      headers: {
        "cf-connecting-ip": address,
        "x-forwarded-for": browser,
        cookie: "__Host-opendesk-relay=" + browser.repeat(43),
      },
    });
  }
  expect(groups[0]?.[0]).toBe(groups[1]?.[0]);
  expect(groups[0]?.[1]).not.toBe(groups[1]?.[1]);
  expect(groups[1]?.[1]).toBe(groups[2]?.[1]);
  expect(groups[1]?.[0]).not.toBe(groups[2]?.[0]);
  expect(groups[3]).toHaveLength(1);
  expect(JSON.stringify(groups)).not.toContain("203.0.113.15");
});

test("a project viewer losing signaling tells the host to end its corresponding peer connection", async () => {
  const { createFakeRoom, createRelayProvider } = await import("./support/fake-room.ts");
  const { sessionRequest } = await import("./contract/support/messages.ts");
  const room = createFakeRoom({
    iceProviders: { cloudflare: createRelayProvider().provider },
    confirmGrant: () => Promise.resolve({ browser: null }),
  });
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  const req = sessionRequest("header.payload.signature", "cloudflare");
  await room.deliver(viewer, req);
  host.take();
  await room.leave(viewer);
  expect(host.take()).toContainEqual({
    type: "session.end",
    code: "viewer-left",
    sessionId: req.sessionId,
    attempt: req.attempt,
  });
});

test("daily relay renewals and refunds use the original network and browser after hibernation", async () => {
  const { createFakeRoom, createRelayProvider } = await import("./support/fake-room.ts");
  const { sessionRequest } = await import("./contract/support/messages.ts");
  const { createStoredRelayUsage } = await import("../src/store/relay-usage.ts");
  const db = createTestDatabase();
  const { provider } = createRelayProvider();
  const usage = createStoredRelayUsage(db, 3600, 36000, "day");
  const room = createFakeRoom(
    { iceProviders: { cloudflare: { ...provider, lifetimeSeconds: 600 } }, relayUsage: usage },
    db,
  );
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  const peer = viewer.peer;
  if (peer.role !== "viewer") throw new Error("expected viewer");
  viewer.connection().savePeer({ ...peer, guardKeys: ["browser", "network"] });
  const request = sessionRequest("header.payload.signature", "cloudflare");
  await room.deliver(viewer, request);
  const period = room.clock.now().toISOString().slice(0, 10);
  expect(host.take().some((m) => m.type === "session.request")).toBe(true);
  for (const id of ["account-hash", ":browser", ":network"])
    expect(await reservedSeconds(db, id, period)).toBe(600);
  room.clock.advance(20_000);
  await room.leave(viewer);
  for (const id of ["account-hash", ":browser", ":network"])
    expect(await reservedSeconds(db, id, period)).toBe(20);
});
