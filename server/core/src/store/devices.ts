import type { Device } from "@dididesk/protocol";
import { and, asc, eq, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { devices } from "../database/schema.ts";

export const MAX_DEVICES_PER_USER = 100;

const device = { key: devices.key, label: devices.label, createdAt: devices.createdAt };

export function listDevices(database: Database, userId: string): Promise<Device[]> {
  return Promise.resolve(
    database
      .select(device)
      .from(devices)
      .where(eq(devices.userId, userId))
      .orderBy(asc(devices.createdAt)),
  );
}

export async function isDeviceOf(
  database: Database,
  userId: string,
  key: string,
): Promise<boolean> {
  const found = await database
    .select({ key: devices.key })
    .from(devices)
    .where(and(eq(devices.userId, userId), eq(devices.key, key)));
  return found.length > 0;
}

export async function saveDevice(
  database: Database,
  entry: Device & { userId: string },
): Promise<Device | null> {
  const { userId, key, label, createdAt } = entry;
  const [saved] = await database
    .insert(devices)
    .select(
      sql`select ${userId}, ${key}, ${label}, ${createdAt}
        where (select count(*) from ${devices} where ${devices.userId} = ${userId}) < ${MAX_DEVICES_PER_USER}
          or exists (select 1 from ${devices} where ${devices.userId} = ${userId} and ${devices.key} = ${key})`,
    )
    .onConflictDoUpdate({ target: [devices.userId, devices.key], set: { label } })
    .returning(device);
  return saved ?? null;
}

export async function deleteDevice(
  database: Database,
  userId: string,
  key: string,
): Promise<boolean> {
  const deleted = await database
    .delete(devices)
    .where(and(eq(devices.userId, userId), eq(devices.key, key)))
    .returning({ key: devices.key });
  return deleted.length > 0;
}
