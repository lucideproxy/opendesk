import type { Device, SignedInBrowser } from "@opendesk/protocol";
import { and, asc, eq, gt, isNotNull, isNull, notExists, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { devices, session } from "../database/schema.ts";

export const MAX_DEVICES_PER_USER = 100;

const device = { key: devices.key, label: devices.label, createdAt: devices.createdAt };

export function listDevices(database: Database, userId: string, now: Date): Promise<Device[]> {
  return Promise.resolve(
    database
      .select(device)
      .from(devices)
      .innerJoin(session, eq(session.id, devices.sessionId))
      .where(and(eq(devices.userId, userId), gt(session.expiresAt, now)))
      .orderBy(asc(devices.createdAt)),
  );
}

export async function findSignedInBrowser(
  database: Database,
  { userId, key }: { userId: string; key: string },
  now: Date,
): Promise<SignedInBrowser | null> {
  const [found] = await database
    .select({ key: devices.key, label: devices.label, signedInAt: session.createdAt })
    .from(devices)
    .innerJoin(session, eq(session.id, devices.sessionId))
    .where(and(eq(devices.userId, userId), eq(devices.key, key), gt(session.expiresAt, now)));
  return found ? { ...found, signedInAt: found.signedInAt.getTime() } : null;
}

export async function saveDevice(
  database: Database,
  entry: Device & { sessionId: string },
): Promise<Device | null> {
  const { sessionId, key, label, createdAt } = entry;
  const [saved] = await database
    .insert(devices)
    .select(
      sql`select ${session.userId}, ${key}, ${label}, ${createdAt}, ${session.id}
        from ${session}
        where ${session.id} = ${sessionId}
          and ((select count(*) from ${devices} where ${devices.userId} = ${session.userId}) < ${MAX_DEVICES_PER_USER}
            or exists (select 1 from ${devices} where ${devices.userId} = ${session.userId} and ${devices.key} = ${key}))`,
    )
    .onConflictDoUpdate({ target: [devices.userId, devices.key], set: { label, sessionId } })
    .returning(device);
  return saved ?? null;
}

export async function endSessionOfDevice(
  database: Database,
  { userId, key }: { userId: string; key: string },
): Promise<string | null> {
  const [found] = await database
    .select({ id: session.id })
    .from(devices)
    .innerJoin(session, eq(session.id, devices.sessionId))
    .where(and(eq(devices.userId, userId), eq(devices.key, key)));
  if (!found) return null;
  await database.delete(session).where(eq(session.id, found.id));
  return found.id;
}

export async function deleteDevicesOfSession(
  database: Database,
  sessionId: string,
): Promise<string[]> {
  const deleted = await database
    .delete(devices)
    .where(eq(devices.sessionId, sessionId))
    .returning({ key: devices.key });
  return deleted.map(({ key }) => key);
}

export type OwnedKey = { userId: string; key: string };

export function listSignedOutDevices(database: Database): Promise<OwnedKey[]> {
  return Promise.resolve(
    database
      .select({ userId: devices.userId, key: devices.key })
      .from(devices)
      .leftJoin(session, eq(session.id, devices.sessionId))
      .where(and(isNotNull(devices.sessionId), isNull(session.id))),
  );
}

export async function deleteSignedOutDevice(
  database: Database,
  { userId, key }: OwnedKey,
): Promise<void> {
  const signedIn = database
    .select({ id: session.id })
    .from(session)
    .where(eq(session.id, devices.sessionId));
  await database
    .delete(devices)
    .where(and(eq(devices.userId, userId), eq(devices.key, key), notExists(signedIn)));
}
