import type { CreatePairingRequest } from "@dididesk/protocol";
import { and, eq, gt, isNull, lte } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { machines, pairings } from "../database/schema.ts";

export type PairingRecord = typeof pairings.$inferSelect;
export type PairingClaimRecord = Pick<
  typeof machines.$inferSelect,
  "issuerKey" | "issuerKind" | "claimProof"
>;

export async function insertPairing(
  database: Database,
  pairing: CreatePairingRequest & { id: string; pollTokenHash: string; expiresAt: number },
  now: number,
): Promise<boolean> {
  await database
    .delete(pairings)
    .where(and(eq(pairings.lookup, pairing.lookup), lte(pairings.expiresAt, now)));
  const inserted = await database
    .insert(pairings)
    .values(pairing)
    .onConflictDoNothing()
    .returning({ id: pairings.id });
  return inserted.length > 0;
}

export async function findPairing(
  database: Database,
  id: string,
): Promise<{ pairing: PairingRecord; claim: PairingClaimRecord | null } | null> {
  const [record] = await database
    .select({
      pairing: pairings,
      claim: {
        issuerKey: machines.issuerKey,
        issuerKind: machines.issuerKind,
        claimProof: machines.claimProof,
      },
    })
    .from(pairings)
    .leftJoin(machines, eq(machines.pairingId, pairings.id))
    .where(eq(pairings.id, id));
  return record ?? null;
}

export async function findOpenPairing(
  database: Database,
  lookup: string,
  now: number,
): Promise<PairingRecord | null> {
  const [record] = await database
    .select({ pairing: pairings })
    .from(pairings)
    .leftJoin(machines, eq(machines.pairingId, pairings.id))
    .where(and(eq(pairings.lookup, lookup), gt(pairings.expiresAt, now), isNull(machines.id)));
  return record?.pairing ?? null;
}

export async function deletePairingsExpiredBefore(
  database: Database,
  instant: number,
): Promise<void> {
  await database.delete(pairings).where(lte(pairings.expiresAt, instant));
}
