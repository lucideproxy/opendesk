import { evictDurableObject, runDurableObjectAlarm, runInDurableObject } from "cloudflare:test";
import { env } from "cloudflare:workers";
import { randomChallenge, randomId } from "@dididesk/grants";
import { schema } from "@dididesk/server";
import { eq } from "drizzle-orm";
import { beforeAll, expect, test } from "vitest";
import {
  connectHost,
  connectViewer,
  database,
  migrateDatabase,
  registerMachine,
} from "./registry.ts";

const LIMIT_SECONDS = 15 * 60;
const CREDENTIAL_SECONDS = 10 * 60;

beforeAll(migrateDatabase);

test("the room's alarm pays for a relayed session and ends it at the limit", async () => {
  const machine = await registerMachine();
  const { machineId } = machine;
  const host = await connectHost(machine);
  const { socket: viewer, grant } = await connectViewer(machine);
  await host.next();
  await viewer.next();
  const sessionId = randomId();
  viewer.send({
    type: "session.request",
    sessionId,
    attempt: 1,
    route: "coturn",
    grant,
    challenge: randomChallenge(),
    video: { codecs: ["h264-high"], maxWidth: 1920, maxHeight: 1080, maxFps: 60 },
  });
  expect(JSON.parse(await viewer.next())).toMatchObject({ type: "session.ice" });
  expect(JSON.parse(await host.next())).toMatchObject({ type: "session.request" });

  const room = env.MACHINE_ROOMS.getByName(machineId);
  const ofMachine = eq(schema.relayLeases.machineId, machineId);
  const [lease] = await database.select().from(schema.relayLeases).where(ofMachine);
  const alarm = await runInDurableObject(room, (_room, state) => state.storage.getAlarm());
  expect(alarm).toBe(lease?.dueAt);

  const passMinute = async () => {
    await database.update(schema.relayLeases).set({ dueAt: Date.now() }).where(ofMachine);
    await evictDurableObject(room);
    expect(await runDurableObjectAlarm(room)).toBe(true);
    const [usage] = await database.select().from(schema.relayUsage);
    return usage?.seconds ?? 0;
  };
  const spent = await passMinute();
  expect(spent).toBeGreaterThanOrEqual(CREDENTIAL_SECONDS + 60);
  expect(spent).toBeLessThanOrEqual(CREDENTIAL_SECONDS + 65);

  await database.update(schema.relayUsage).set({ seconds: LIMIT_SECONDS });
  await passMinute();
  expect(JSON.parse(await viewer.next())).toMatchObject({ code: "relay-limit", sessionId });
  expect(JSON.parse(await host.next())).toMatchObject({ type: "session.end", sessionId });
  expect(await database.select().from(schema.relayLeases).where(ofMachine)).toEqual([]);
});
