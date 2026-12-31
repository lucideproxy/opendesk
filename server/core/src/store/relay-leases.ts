import { and, asc, eq, isNotNull, isNull, lte, min, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { relayLeases } from "../database/schema.ts";

export type RelayLease = typeof relayLeases.$inferSelect;
export type NewRelayLease = Omit<RelayLease, "revocation" | "endedAt" | "guardKeys"> & {
  guardKeys?: string[] | undefined;
};
export type RelayLeaseStore = {
  open(lease: NewRelayLease, machineLimit: number): Promise<boolean>;
  setRevocation(id: string, revocation: string | null): Promise<void>;
  setDue(id: string, dueAt: number): Promise<void>;
  end(id: string, at: number): Promise<RelayLease | null>;
  remove(id: string): Promise<void>;
  listDue(machineId: string, now: number): Promise<RelayLease[]>;
  nextDue(machineId: string): Promise<number | null>;
};

export function createRelayLeaseStore(database: Database): RelayLeaseStore {
  return {
    async open({ id, machineId, accountHash, route, startedAt, dueAt, guardKeys }, machineLimit) {
      const opened = await database
        .insert(relayLeases)
        .select(
          sql`select ${id}, ${machineId}, ${accountHash}, ${route}, null, ${startedAt}, null, ${dueAt}, ${guardKeys?.length ? JSON.stringify(guardKeys) : null}
            where (select count(*) from ${relayLeases}
              where ${relayLeases.machineId} = ${machineId}
                and (${relayLeases.endedAt} is null or ${relayLeases.route} = ${route})
            ) < ${machineLimit}`,
        )
        .returning({ id: relayLeases.id });
      return opened.length > 0;
    },
    async setRevocation(id, revocation) {
      await database.update(relayLeases).set({ revocation }).where(eq(relayLeases.id, id));
    },
    async setDue(id, dueAt) {
      await database.update(relayLeases).set({ dueAt }).where(eq(relayLeases.id, id));
    },
    async end(id, at) {
      const [lease] = await database
        .update(relayLeases)
        .set({ endedAt: at })
        .where(and(eq(relayLeases.id, id), isNull(relayLeases.endedAt)))
        .returning();
      return lease ?? null;
    },
    async remove(id) {
      await database.delete(relayLeases).where(eq(relayLeases.id, id));
    },
    async listDue(machineId, now) {
      return database
        .select()
        .from(relayLeases)
        .where(and(eq(relayLeases.machineId, machineId), lte(relayLeases.dueAt, now)))
        .orderBy(asc(relayLeases.dueAt));
    },
    async nextDue(machineId) {
      const [row] = await database
        .select({ dueAt: min(relayLeases.dueAt) })
        .from(relayLeases)
        .where(eq(relayLeases.machineId, machineId));
      return row?.dueAt ?? null;
    },
  };
}

export async function listMachinesWithLeases(database: Database): Promise<string[]> {
  const rows = await database
    .selectDistinct({ machineId: relayLeases.machineId })
    .from(relayLeases);
  return rows.map(({ machineId }) => machineId);
}

export async function deleteLeasesEndedBefore(database: Database, instant: number): Promise<void> {
  await database
    .delete(relayLeases)
    .where(and(isNotNull(relayLeases.endedAt), lte(relayLeases.endedAt, instant)));
}
