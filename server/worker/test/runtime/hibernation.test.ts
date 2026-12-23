import { evictDurableObject, runInDurableObject } from "cloudflare:test";
import { env } from "cloudflare:workers";
import { randomChallenge, randomId } from "@dididesk/grants";
import { beforeAll, expect, test } from "vitest";
import { connectHost, connectViewer, migrateDatabase, registerMachine } from "./registry.ts";

beforeAll(migrateDatabase);

function parse(text: string): Record<string, unknown> {
  return JSON.parse(text) as Record<string, unknown>;
}

async function openSession() {
  const machine = await registerMachine();
  const host = await connectHost(machine);
  const { socket: viewer, grant } = await connectViewer(machine);
  await host.next();
  await viewer.next();
  const sessionId = randomId();
  viewer.send({
    type: "session.request",
    sessionId,
    attempt: 1,
    route: "direct",
    grant,
    challenge: randomChallenge(),
    video: { codecs: ["h264-high"], maxWidth: 1920, maxHeight: 1080, maxFps: 60 },
  });
  expect(parse(await viewer.next())).toMatchObject({ type: "session.ice", sessionId });
  expect(parse(await host.next())).toMatchObject({ type: "session.request", sessionId });
  const room = env.MACHINE_ROOMS.getByName(machine.machineId);
  return { machine, host, viewer, sessionId, room };
}

test("a session keeps working after the room is evicted", async () => {
  const { machine, host, viewer, sessionId, room } = await openSession();
  const before = await runInDurableObject(room, (instance) => {
    Object.assign(instance, { marker: "in memory" });
    return "marker" in instance;
  });
  await evictDurableObject(room);
  const after = await runInDurableObject(room, (instance) => "marker" in instance);
  expect([before, after]).toEqual([true, false]);

  const candidate = { type: "session.candidate", sessionId, attempt: 1, candidate: null };
  host.send(candidate);
  expect(parse(await viewer.next())).toEqual(candidate);
  await evictDurableObject(room);
  viewer.send(candidate);
  expect(parse(await host.next())).toEqual(candidate);

  await evictDurableObject(room);
  const { socket: second } = await connectViewer(machine);
  expect(parse(await second.next())).toMatchObject({ type: "server.ready", hostOnline: true });
});

test("viewers hear about a host that leaves while the room is evicted", async () => {
  const { host, viewer, room } = await openSession();
  await evictDurableObject(room);
  host.close();
  expect(parse(await viewer.next())).toEqual({ type: "server.presence", hostOnline: false });
  expect(await room.hostOnline()).toBe(false);
});

test("the runtime answers pings itself and the room can tell when", async () => {
  const { host, room } = await openSession();
  await evictDurableObject(room);
  const started = Date.now();
  host.send("ping");
  expect(await host.next()).toBe("pong");
  const answeredAt = await runInDurableObject(room, (_instance, state) =>
    state.getWebSockets().map((socket) => state.getWebSocketAutoResponseTimestamp(socket)),
  );
  const [pong] = answeredAt.filter((instant) => instant !== null);
  expect(pong?.getTime()).toBeGreaterThanOrEqual(started - 1000);
});
