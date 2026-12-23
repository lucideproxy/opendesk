import type { RateLimiter, RateLimitRule } from "@dididesk/server";
import type { WorkerEnvironment } from "./environment.ts";

export function createRateLimiter(environment: WorkerEnvironment): RateLimiter {
  const bindings: Record<RateLimitRule, RateLimit> = {
    "sign-in": environment.SIGN_IN_LIMITER,
    "sign-in-email": environment.SIGN_IN_EMAIL_LIMITER,
    mail: environment.MAIL_LIMITER,
    "pairing-create": environment.PAIRING_CREATE_LIMITER,
    "pairing-lookup": environment.PAIRING_LOOKUP_LIMITER,
    "session-request": environment.SESSION_REQUEST_LIMITER,
  };
  return {
    async consume(rule, key) {
      const { success } = await bindings[rule].limit({ key });
      return success;
    },
  };
}
