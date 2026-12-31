import { and, eq, lt, lte, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { relayUsage } from "../database/schema.ts";
import type { RelayUsage } from "../ice/usage.ts";

export function monthOf(at: Date): string {
  return at.toISOString().slice(0, 7);
}

export async function reservedSeconds(
  database: Database,
  accountHash: string,
  month: string,
): Promise<number> {
  const [row] = await database
    .select({ seconds: relayUsage.seconds })
    .from(relayUsage)
    .where(and(eq(relayUsage.userHash, accountHash), eq(relayUsage.month, month)));
  return row?.seconds ?? 0;
}

export function createStoredRelayUsage(
  database: Database,
  limitSeconds: number,
  totalSeconds: number | null = null,
): RelayUsage {
  return {
    reserveCredentialLifetime: totalSeconds !== null,
    async reserve(accountHash, seconds, at) {
      const month = monthOf(at);
      const withinTotal =
        totalSeconds === null
          ? sql``
          : sql`
        and (select coalesce(sum(${relayUsage.seconds}), 0) from ${relayUsage}
          where ${relayUsage.month} = ${month}) <= ${totalSeconds - seconds}`;
      const reserved = await database
        .insert(relayUsage)
        .select(
          sql`select ${accountHash}, ${month}, ${seconds} where ${seconds} <= ${limitSeconds} ${withinTotal}`,
        )
        .onConflictDoUpdate({
          target: [relayUsage.userHash, relayUsage.month],
          set: { seconds: sql`${relayUsage.seconds} + ${seconds}` },
          setWhere: lte(relayUsage.seconds, limitSeconds - seconds),
        })
        .returning({ seconds: relayUsage.seconds });
      return reserved.length > 0;
    },
    async recordOverdue(accountHash, seconds, at) {
      await database
        .insert(relayUsage)
        .values({ userHash: accountHash, month: monthOf(at), seconds })
        .onConflictDoUpdate({
          target: [relayUsage.userHash, relayUsage.month],
          set: { seconds: sql`${relayUsage.seconds} + ${seconds}` },
        });
    },
    async giveBack(accountHash, seconds, at) {
      await database
        .update(relayUsage)
        .set({ seconds: sql`max(0, ${relayUsage.seconds} - ${seconds})` })
        .where(and(eq(relayUsage.userHash, accountHash), eq(relayUsage.month, monthOf(at))));
    },
  };
}

export async function deleteUsageBefore(database: Database, month: string): Promise<void> {
  await database.delete(relayUsage).where(lt(relayUsage.month, month));
}
