import { and, eq, inArray, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { relayUsage } from "../database/schema.ts";

export function subjects(accountHash: string, guardKeys?: string[] | null) {
  return [accountHash, ...Array.from(new Set(guardKeys), (key) => `:${key}`)];
}

export async function reserveTogether(
  database: Database,
  keys: string[],
  period: string,
  seconds: number,
  limit: number,
  total: number | null,
) {
  const ids = JSON.stringify(keys);
  const shared =
    total === null
      ? sql``
      : sql`and (select coalesce(sum(${relayUsage.seconds}),0)
    from ${relayUsage} where ${relayUsage.month}=${period} and substr(${relayUsage.userHash},1,1) <> ':') <= ${total - seconds}`;
  const reserved = await database
    .insert(relayUsage)
    .select(
      sql`
   select value, ${period}, ${seconds} from json_each(${ids})
   where ${seconds}<=${limit} and not exists (
    select 1 from ${relayUsage}
    where ${relayUsage.month}=${period}
      and ${relayUsage.userHash} in (select value from json_each(${ids}))
      and ${relayUsage.seconds} > ${limit - seconds}
   ) ${shared}`,
    )
    .onConflictDoUpdate({
      target: [relayUsage.userHash, relayUsage.month],
      set: { seconds: sql`${relayUsage.seconds}+${seconds}` },
    })
    .returning({ seconds: relayUsage.seconds });
  return reserved.length === keys.length;
}

export async function overdueTogether(
  database: Database,
  keys: string[],
  period: string,
  seconds: number,
) {
  await database
    .insert(relayUsage)
    .values(keys.map((userHash) => ({ userHash, month: period, seconds })))
    .onConflictDoUpdate({
      target: [relayUsage.userHash, relayUsage.month],
      set: { seconds: sql`${relayUsage.seconds}+${seconds}` },
    });
}

export async function refundTogether(
  database: Database,
  keys: string[],
  period: string,
  seconds: number,
) {
  await database
    .update(relayUsage)
    .set({ seconds: sql`max(0, ${relayUsage.seconds}-${seconds})` })
    .where(and(eq(relayUsage.month, period), inArray(relayUsage.userHash, keys)));
}
