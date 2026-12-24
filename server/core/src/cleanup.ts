import { lte } from "drizzle-orm";
import type { Database } from "./database/database.ts";
import { session, verification } from "./database/schema.ts";
import { PAIRING_LIFETIME_MS } from "./pairing-lifetime.ts";
import { deleteSignedOutDevices } from "./store/devices.ts";
import { deletePairingsExpiredBefore } from "./store/pairings.ts";
import { deleteLeasesEndedBefore } from "./store/relay-leases.ts";
import { deleteUsageBefore, monthOf } from "./store/relay-usage.ts";

const LONGEST_CREDENTIAL_MS = 2 * 86_400_000;

export async function cleanUp(database: Database, now: Date): Promise<void> {
  await deletePairingsExpiredBefore(database, now.getTime() - PAIRING_LIFETIME_MS);
  await database.delete(session).where(lte(session.expiresAt, now));
  await deleteSignedOutDevices(database);
  await database.delete(verification).where(lte(verification.expiresAt, now));
  await deleteLeasesEndedBefore(database, now.getTime() - LONGEST_CREDENTIAL_MS);
  await deleteUsageBefore(database, monthOf(now));
}
