import type { RelayAllowance } from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import { dayOf, monthOf, nextDayStart, periodKey } from "../../ice/relay-period.ts";
import { reservedSeconds } from "../../store/relay-usage.ts";
import { identifyUser } from "../../support/security-events.ts";
import { requireUser } from "../authentication.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { UserEnvironment } from "../environment.ts";

export function usageRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, clock, configuration } = dependencies;
  const routes = new Hono<UserEnvironment>();
  routes.use(requireUser(dependencies, auth));
  routes.get("/", async (context) => {
    const { accountHash, userHash } = await identifyUser(context.get("userId"));
    const now = clock.now();
    const { relayBudget } = configuration;
    const period = relayBudget?.period ?? "month";
    const allowance: RelayAllowance = {
      month: monthOf(now),
      ...(period === "day" && { day: dayOf(now), resetsAt: nextDayStart(now).toISOString() }),
      ...(dependencies.turnUsage && { cloudflare: await dependencies.turnUsage(userHash, now) }),
      reservedSeconds: await reservedSeconds(database, accountHash, periodKey(period, now)),
      limitSeconds: relayBudget?.accountSeconds ?? null,
    };
    return context.json(allowance);
  });
  return routes;
}
