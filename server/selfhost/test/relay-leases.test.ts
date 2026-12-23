import { afterAll, describe, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import { schema } from "@dididesk/server";
import { migrationsFolder } from "@dididesk/server/migrations";
import { openDatabase } from "../src/database.ts";
import { startServer } from "../src/server.ts";
import { readSettings } from "../src/settings.ts";
import { DASHBOARD_FIXTURE, temporaryFolder } from "./support/selfhost-server.ts";

const folders: string[] = [];
afterAll(() => Promise.all(folders.map((folder) => rm(folder, { recursive: true }))));

async function databaseWithLease(dueInMs: number): Promise<string> {
  const folder = await temporaryFolder();
  folders.push(folder);
  const path = join(folder, "dididesk.sqlite");
  const { database, close } = openDatabase(path, migrationsFolder);
  await database.insert(schema.relayLeases).values({
    id: "lease-left-behind",
    machineId: "machine-that-was-connected",
    accountHash: "account",
    route: "coturn",
    startedAt: Date.now() - 60_000,
    dueAt: Date.now() + dueInMs,
  });
  close();
  return path;
}

async function leasesAfter(path: string, waitMs: number): Promise<number> {
  const server = await startServer(
    readSettings({
      PUBLIC_ORIGIN: "https://desk.example",
      AUTH_SECRET: "lease-test-secret-0123456789abcdef",
      COTURN_URLS: "turn:turn.desk.example:3478",
      COTURN_SECRET: "shared",
      HOST: "127.0.0.1",
      PORT: "0",
      DIDIDESK_DATABASE: path,
      DIDIDESK_DASHBOARD_DIR: DASHBOARD_FIXTURE,
    }),
  );
  await Bun.sleep(waitMs);
  await server.stop();
  const { database, close } = openDatabase(path, migrationsFolder);
  const left = await database.select().from(schema.relayLeases);
  close();
  return left.length;
}

describe("relay leases left from an earlier run", () => {
  test("are settled at startup when already due", async () => {
    expect(await leasesAfter(await databaseWithLease(-1000), 100)).toBe(0);
  });

  test("are settled by a timer when they fall due later", async () => {
    expect(await leasesAfter(await databaseWithLease(400), 1000)).toBe(0);
  });

  test("do not keep the server running while they are not due", async () => {
    expect(await leasesAfter(await databaseWithLease(3_600_000), 100)).toBe(1);
  });
});
