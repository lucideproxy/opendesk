import { eq } from "drizzle-orm";
import type { MiddlewareHandler } from "hono";
import * as v from "valibot";
import type { Database } from "../database/database.ts";
import { user } from "../database/schema.ts";
import { describeError } from "../support/log.ts";
import {
  type AuthEventName,
  type AuthOutcome,
  identifyUser,
  type SecurityEvents,
} from "../support/security-events.ts";
import type { AppDependencies } from "./dependencies.ts";
import type { AppEnvironment } from "./environment.ts";

const SignedIn = v.object({ user: v.object({ id: v.string() }) });
const Unconfirmed = v.object({ code: v.literal("EMAIL_NOT_VERIFIED") });

type AuthResult = { outcome: AuthOutcome; userId?: string };

async function accountExists(database: Database, id: string): Promise<boolean> {
  const found = await database.select({ id: user.id }).from(user).where(eq(user.id, id)).limit(1);
  return found.length > 0;
}

async function readResult(database: Database, response: Response): Promise<AuthResult> {
  const { status } = response;
  if (status === 429) return { outcome: "rate-limited" };
  if (status >= 500) return { outcome: "failed" };
  if (status !== 200 && status !== 403) return { outcome: "refused" };
  const body: unknown = await response.clone().json();
  if (status === 403) return { outcome: v.is(Unconfirmed, body) ? "unconfirmed" : "refused" };
  const { id } = v.parse(SignedIn, body).user;
  return (await accountExists(database, id))
    ? { outcome: "succeeded", userId: id }
    : { outcome: "refused" };
}

export function recordAuthEvents(
  { database, clientAddress, log }: AppDependencies,
  events: SecurityEvents,
  event: AuthEventName,
): MiddlewareHandler<AppEnvironment> {
  return async (context, next) => {
    await next();
    if (!events.enabled) return;
    try {
      const { outcome, userId } = await readResult(database, context.res);
      events.record({
        event,
        outcome,
        source: context.get("address"),
        address: clientAddress(context.req.raw),
        ...(userId !== undefined && (await identifyUser(userId))),
      });
    } catch (error) {
      const message = "recording a security event failed";
      log({ level: "error", message, error: describeError(error) });
    }
  };
}
