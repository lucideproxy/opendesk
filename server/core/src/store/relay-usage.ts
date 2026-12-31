import { and, eq, lt, or, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { relayUsage } from "../database/schema.ts";
import { dayOf, monthOf, periodKey, periodStart, type RelayPeriod } from "../ice/relay-period.ts";
import type { RelayUsage } from "../ice/usage.ts";
import { reserveTogether, overdueTogether, refundTogether, subjects } from "./relay-reservation.ts";

export async function reservedSeconds(
  database: Database,
  accountHash: string,
  period: string,
): Promise<number> {
  const [row] = await database
    .select({ seconds: relayUsage.seconds })
    .from(relayUsage)
    .where(and(eq(relayUsage.userHash, accountHash), eq(relayUsage.month, period)));
  return row?.seconds ?? 0;
}

export function createStoredRelayUsage(
  database: Database,
  limitSeconds: number,
  totalSeconds: number | null = null,
  period: RelayPeriod = "month",
): RelayUsage {
  const keyOf = (at: Date) => periodKey(period, at);
  return {
    reserveCredentialLifetime: totalSeconds !== null,
    periodStart: (at) => periodStart(period, at),
    reserve(accountHash, seconds, at, guardKeys) {
      return reserveTogether(
        database,
        subjects(accountHash, guardKeys),
        keyOf(at),
        seconds,
        limitSeconds,
        totalSeconds,
      );
    },
    recordOverdue(accountHash, seconds, at, guardKeys) {
      return overdueTogether(database, subjects(accountHash, guardKeys), keyOf(at), seconds);
    },
    giveBack(accountHash, seconds, at, guardKeys) {
      return refundTogether(database, subjects(accountHash, guardKeys), keyOf(at), seconds);
    },
  };
}

export async function deletePastUsage(database: Database, now: Date): Promise<void> {
  const today = dayOf(now);
  await database
    .delete(relayUsage)
    .where(
      or(
        lt(relayUsage.month, monthOf(now)),
        and(sql`length(${relayUsage.month}) = ${today.length}`, lt(relayUsage.month, today)),
      ),
    );
}
