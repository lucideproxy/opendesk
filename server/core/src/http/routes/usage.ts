import type { RelayAllowance } from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import { monthOf, reservedSeconds } from "../../store/relay-usage.ts";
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
    const month = monthOf(now);
    const minutes = configuration.relayMinutesPerMonth;
    const allowance: RelayAllowance = {
      month,
      ...(dependencies.turnUsage && { cloudflare: await dependencies.turnUsage(userHash, now) }),
      reservedSeconds: await reservedSeconds(database, accountHash, month),
      limitSeconds: minutes === null ? null : minutes * 60,
    };
    return context.json(allowance);
  });
  return routes;
}
