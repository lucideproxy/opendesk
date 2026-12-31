import type { AppDependencies } from "@opendesk/server";
import type { WorkerEnvironment } from "./environment.ts";
import { readTurnUsage } from "./turn-usage.ts";

type Totals = Awaited<ReturnType<typeof readTurnUsage>>;
const recent = new Map<string, { expires: number; totals: Totals }>();
const MAX_ENTRIES = 256;

export function turnUsage(
  environment: Partial<
    Pick<WorkerEnvironment, "TURN_KEY_ID" | "TURN_ANALYTICS_TOKEN" | "TURN_ANALYTICS_ACCOUNT_ID">
  >,
  read: typeof readTurnUsage = readTurnUsage,
): AppDependencies["turnUsage"] {
  const token = environment.TURN_ANALYTICS_TOKEN?.trim();
  const accountId = environment.TURN_ANALYTICS_ACCOUNT_ID?.trim();
  const keyId = environment.TURN_KEY_ID?.trim();
  if (!token || !accountId || !keyId) return undefined;
  return async (userHash, now) => {
    const key = JSON.stringify([accountId, keyId, userHash]);
    const cached = recent.get(key);
    if (cached && cached.expires > now.getTime()) return cached.totals;
    const totals = await read({ token, accountId, keyId }, userHash, now);
    recent.delete(key);
    if (recent.size >= MAX_ENTRIES) {
      const oldest = recent.keys().next().value;
      if (oldest !== undefined) recent.delete(oldest);
    }
    recent.set(key, { totals, expires: now.getTime() + (totals ? 300_000 : 60_000) });
    return totals;
  };
}
