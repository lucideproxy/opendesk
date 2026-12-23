import { RATE_LIMIT_PERIOD_SECONDS, RATE_LIMITS } from "@dididesk/server";
import { expect, test } from "vitest";
import { readWorkerConfig } from "./worker-config.ts";

test("the rate limit bindings match the limits the server documents", () => {
  const { ratelimits = [] } = readWorkerConfig();
  const configured = Object.fromEntries(ratelimits.map(({ name, simple }) => [name, simple]));
  const period = RATE_LIMIT_PERIOD_SECONDS;
  expect(configured).toEqual({
    SIGN_IN_LIMITER: { limit: RATE_LIMITS["sign-in"], period },
    SIGN_IN_EMAIL_LIMITER: { limit: RATE_LIMITS["sign-in-email"], period },
    MAIL_LIMITER: { limit: RATE_LIMITS.mail, period },
    PAIRING_CREATE_LIMITER: { limit: RATE_LIMITS["pairing-create"], period },
    PAIRING_LOOKUP_LIMITER: { limit: RATE_LIMITS["pairing-lookup"], period },
    SESSION_REQUEST_LIMITER: { limit: RATE_LIMITS["session-request"], period },
  });
});
