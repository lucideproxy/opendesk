import type { ClaimPairingRequest, FormFactor, Machine } from "@opendesk/protocol";
import { and, asc, eq, exists, gt, isNull, type SQL, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { machines, pairings } from "../database/schema.ts";
import type { Actor } from "./actor.ts";

export type MachineRecord = typeof machines.$inferSelect;

function ownedBy(actor: Actor): SQL | undefined {
  return actor.kind === "user"
    ? eq(machines.ownerId, actor.userId)
    : and(eq(machines.projectKey, actor.projectKey), eq(machines.projectUser, actor.projectUser));
}

export function toMachine(record: MachineRecord, online: boolean): Machine {
  const { id, name, platform, hostKey, lastSeenAt, formFactor } = record;
  const machine = { id, name, platform, hostKey, online, lastSeenAt };
  return formFactor === null ? machine : { ...machine, formFactor };
}

export async function findMachine(database: Database, id: string): Promise<MachineRecord | null> {
  const [record] = await database.select().from(machines).where(eq(machines.id, id));
  return record ?? null;
}

export async function isMachineOf(database: Database, actor: Actor, id: string): Promise<boolean> {
  const found = await database
    .select({ id: machines.id })
    .from(machines)
    .where(and(eq(machines.id, id), ownedBy(actor)));
  return found.length > 0;
}

export function listMachines(database: Database, actor: Actor): Promise<MachineRecord[]> {
  return Promise.resolve(
    database.select().from(machines).where(ownedBy(actor)).orderBy(asc(machines.createdAt)),
  );
}

export async function claimMachine(
  database: Database,
  claim: { pairingId: string; actor: Actor; request: ClaimPairingRequest; now: number },
): Promise<string | null> {
  const { pairingId, actor, request, now } = claim;
  const ownerId = actor.kind === "user" ? actor.userId : null;
  const projectKey = actor.kind === "project" ? actor.projectKey : null;
  const projectUser = actor.kind === "project" ? actor.projectUser : null;
  const [machine] = await database
    .insert(machines)
    .select(
      database
        .select({
          id: pairings.machineId,
          name: pairings.name,
          platform: pairings.platform,
          hostKey: pairings.hostKey,
          ownerId: sql<string | null>`${ownerId}`.as("owner_id"),
          projectKey: sql<string | null>`${projectKey}`.as("project_key"),
          projectUser: sql<string | null>`${projectUser}`.as("project_user"),
          pairingId: sql<string>`${pairings.id}`.as("pairing_id"),
          issuerKey: sql<string>`${request.issuerKey}`.as("issuer_key"),
          issuerKind: sql<typeof request.issuerKind>`${request.issuerKind}`.as("issuer_kind"),
          claimProof: sql<string>`${request.claimProof}`.as("claim_proof"),
          createdAt: sql<number>`${now}`.as("created_at"),
          lastSeenAt: sql<number | null>`null`.as("last_seen_at"),
          formFactor: sql<FormFactor | null>`null`.as("form_factor"),
        })
        .from(pairings)
        .where(and(eq(pairings.id, pairingId), gt(pairings.expiresAt, now))),
    )
    .onConflictDoNothing()
    .returning({ id: machines.id });
  return machine?.id ?? null;
}

export async function renameMachine(
  database: Database,
  actor: Actor,
  id: string,
  name: string,
): Promise<MachineRecord | null> {
  const [record] = await database
    .update(machines)
    .set({ name })
    .where(and(eq(machines.id, id), ownedBy(actor)))
    .returning();
  return record ?? null;
}

export async function deleteMachine(
  database: Database,
  actor: Actor,
  id: string,
  replacement?: { previous: MachineRecord; current: MachineRecord },
): Promise<boolean> {
  const guard = and(
    eq(machines.id, id),
    ownedBy(actor),
    replacement && unchangedPair(database, replacement),
  );
  const deleted = await database.delete(machines).where(guard).returning({ id: machines.id });
  return deleted.length > 0;
}

export async function retireMachine(
  database: Database,
  { id, hostKey, pairingId }: MachineRecord,
  ownerId: string,
): Promise<boolean> {
  const deleted = await database
    .delete(machines)
    .where(
      and(
        eq(machines.id, id),
        eq(machines.hostKey, hostKey),
        eq(machines.pairingId, pairingId),
        eq(machines.ownerId, ownerId),
      ),
    )
    .returning({ id: machines.id });
  return deleted.length > 0;
}

function unchangedPair(
  database: Database,
  { previous, current }: { previous: MachineRecord; current: MachineRecord },
) {
  return and(
    eq(machines.pairingId, previous.pairingId),
    eq(machines.name, previous.name),
    previous.lastSeenAt === null
      ? isNull(machines.lastSeenAt)
      : eq(machines.lastSeenAt, previous.lastSeenAt),
    exists(
      database
        .select({ id: machines.id })
        .from(machines)
        .where(and(eq(machines.id, current.id), eq(machines.pairingId, current.pairingId))),
    ),
  );
}

export async function recordMachineSeen(
  database: Database,
  id: string,
  at: number,
  formFactor?: FormFactor,
): Promise<void> {
  await database
    .update(machines)
    .set({ lastSeenAt: at, ...(formFactor && { formFactor }) })
    .where(eq(machines.id, id));
}
