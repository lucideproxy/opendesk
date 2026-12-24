import { and, eq, gt } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { devices, machines, session } from "../database/schema.ts";

export async function listMachineIssuers(
  database: Database,
  machineId: string,
  now: Date,
): Promise<string[] | null> {
  const rows = await database
    .select({ projectKey: machines.projectKey, deviceKey: devices.key })
    .from(machines)
    .leftJoin(session, and(eq(session.userId, machines.ownerId), gt(session.expiresAt, now)))
    .leftJoin(devices, and(eq(devices.userId, machines.ownerId), eq(devices.sessionId, session.id)))
    .where(eq(machines.id, machineId));
  if (rows.length === 0) return null;
  return rows.flatMap(({ projectKey, deviceKey }) => projectKey ?? deviceKey ?? []);
}
