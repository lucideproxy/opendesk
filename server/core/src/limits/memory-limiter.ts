import type { Clock } from "../support/clock.ts";
import { RATE_LIMIT_PERIOD_SECONDS, RATE_LIMITS, type RateLimiter } from "./limiter.ts";

const PERIOD_MS = RATE_LIMIT_PERIOD_SECONDS * 1000;

export function createMemoryRateLimiter(clock: Clock): RateLimiter {
  let nextSweep = 0;
  const counts = new Map<string, { count: number; expiresAt: number }>();
  return {
    consume(rule, key) {
      const now = clock.now().getTime();
      if (now >= nextSweep) {
        for (const [id, window] of counts) if (window.expiresAt <= now) counts.delete(id);
        nextSweep = now + PERIOD_MS;
      }
      const bucket = `${rule}\n${key}`;
      let window = counts.get(bucket);
      if (!window || window.expiresAt <= now) {
        window = { count: 0, expiresAt: now + PERIOD_MS };
        counts.set(bucket, window);
      }
      if (window.count >= RATE_LIMITS[rule]) return Promise.resolve(false);
      window.count += 1;
      return Promise.resolve(true);
    },
  };
}
