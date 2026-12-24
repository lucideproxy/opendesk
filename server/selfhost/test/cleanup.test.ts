import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import { jsonLog, schema } from "@opendesk/server";
import { migrationsFolder } from "@opendesk/server/migrations";
import { scheduleCleanup } from "../src/cleanup-schedule.ts";
import { openDatabase } from "../src/database.ts";
import { temporaryFolder } from "./support/selfhost-server.ts";

const NOW = new Date("2030-01-01T12:00:00Z");
const HOUR_MS = 3_600_000;

let folder: string;
beforeAll(async () => {
  folder = await temporaryFolder();
});
afterAll(() => rm(folder, { recursive: true }));

function pairing(id: string, expiresAt: number) {
  return {
    id,
    lookup: id,
    machineId: id,
    hostKey: "key",
    name: "Studio Mac",
    platform: "macos" as const,
    hostProof: "proof",
    pollTokenHash: "hash",
    expiresAt,
  };
}

describe("scheduled cleanup", () => {
  test("removes long expired pairings at startup and keeps open ones", async () => {
    const { database, close } = openDatabase(join(folder, "db.sqlite"), migrationsFolder);
    await database
      .insert(schema.pairings)
      .values([
        pairing("expired", NOW.getTime() - HOUR_MS),
        pairing("open", NOW.getTime() + 60_000),
      ]);
    const hub = { disconnectIssuer: () => Promise.resolve() };
    const stop = scheduleCleanup({ database, hub }, { now: () => NOW }, jsonLog);
    await stop();
    const left = await database.select({ id: schema.pairings.id }).from(schema.pairings);
    expect(left).toEqual([{ id: "open" }]);
    close();
  });
});
