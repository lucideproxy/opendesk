import { createScheduledController } from "cloudflare:test";
import { env, exports } from "cloudflare:workers";
import { randomChallenge, randomId } from "@dididesk/grants";
import { schema } from "@dididesk/server";
import { preparePasswordReset } from "@dididesk/server/password-reset";
import { scryptPasswords } from "@dididesk/server/passwords";
import { beforeAll, expect, test } from "vitest";
import worker from "../../src/index.ts";
import { database, migrateDatabase } from "./registry.ts";

const HOUR_MS = 3_600_000;

beforeAll(migrateDatabase);

function pairing(lookup: string, expiresAt: number) {
  return {
    id: randomId(),
    lookup,
    machineId: randomId(),
    hostKey: randomChallenge(),
    name: "Studio Mac",
    platform: "macos" as const,
    hostProof: randomChallenge(),
    pollTokenHash: randomChallenge(),
    expiresAt,
  };
}

async function post(path: string, body: unknown): Promise<number> {
  const response = await exports.default.fetch(`https://opendesk.example/api/auth/${path}`, {
    method: "POST",
    headers: { origin: "https://opendesk.example", "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  await response.text();
  return response.status;
}

test("the scheduled run removes stale pairings and keeps open ones", async () => {
  const now = Date.now();
  const rows = [pairing("AAAAA", now - HOUR_MS), pairing("BBBBB", now + HOUR_MS)];
  await database.insert(schema.pairings).values(rows);
  const controller = createScheduledController({
    scheduledTime: new Date(now),
    cron: "17 * * * *",
  });
  await worker.scheduled(controller, env);
  const kept = await database.select({ lookup: schema.pairings.lookup }).from(schema.pairings);
  expect(kept).toEqual([{ lookup: "BBBBB" }]);
});

test("passwords hash and verify inside the Workers runtime", async () => {
  const hash = await scryptPasswords.hash("hunter2");
  expect(await scryptPasswords.verify({ hash, password: "hunter2" })).toBe(true);
  expect(await scryptPasswords.verify({ hash, password: "hunter3" })).toBe(false);
});

test("a reset link sets a new password once", async () => {
  const now = new Date();
  const account = { id: randomId(), name: "Ada", email: "ada@example.com" };
  await database.insert(schema.user).values({ ...account, createdAt: now, updatedAt: now });
  const expired = await preparePasswordReset(account.id, new Date(now.getTime() - HOUR_MS));
  const { token, record } = await preparePasswordReset(account.id, now);
  await database.insert(schema.verification).values([expired.record, record]);
  const password = "chosen-test-password";
  expect(await post("reset-password", { token: expired.token, newPassword: password })).toBe(400);
  expect(await post("reset-password", { token, newPassword: password })).toBe(200);
  expect(await post("reset-password", { token, newPassword: password })).toBe(400);
  expect(await post("sign-in/email", { email: account.email, password })).toBe(200);
});

test("a signaling upgrade cannot smuggle its own peer into a room", async () => {
  const machineId = randomId();
  const peer = { role: "host", id: randomId(), machineId, pingedAt: Date.now() };
  const response = await exports.default.fetch(
    `https://opendesk.example/api/signal/${machineId}?role=host`,
    { headers: { upgrade: "websocket", "x-dididesk-peer": JSON.stringify(peer) } },
  );
  expect(response.status).toBe(401);
  await response.text();
  expect(await env.MACHINE_ROOMS.getByName(machineId).hostOnline()).toBe(false);
});
