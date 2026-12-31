import { type HostClaims, readIssuer, verifyHostToken } from "@opendesk/grants";
import { Token } from "@opendesk/protocol";
import { type Context, Hono } from "hono";
import * as v from "valibot";
import type { Database } from "../../database/database.ts";
import { findMachine, retireMachine } from "../../store/machines.ts";
import { readBearer } from "../authentication.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { AppEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";
import { limitByAddress } from "../rate-limit.ts";

export const RETIRE_PATH = "/api/host/retire";

async function requireRetireClaim(
  context: Context,
  { clock, configuration }: AppDependencies,
): Promise<HostClaims> {
  const token = readBearer(context);
  const hostKey = v.is(Token, token) ? readIssuer(token) : null;
  const audience = `${configuration.publicOrigin}${RETIRE_PATH}`;
  const claims =
    token && hostKey ? await verifyHostToken(token, hostKey, audience, { now: clock.now() }) : null;
  if (!claims) throw new ApiFailure("unauthorized", "invalid retire token");
  return claims;
}

async function findClaimed(database: Database, { mid, iss }: HostClaims) {
  const machine = await findMachine(database, mid);
  return machine?.hostKey === iss ? machine : null;
}

export function retireRoutes(dependencies: AppDependencies) {
  const { database, hub, limiter } = dependencies;
  const routes = new Hono<AppEnvironment>();
  routes.post("/", limitByAddress(limiter, "pairing-create"), async (context) => {
    const claims = await requireRetireClaim(context, dependencies);
    const machine = await findClaimed(database, claims);
    if (!machine) throw new ApiFailure("not-found", "no such machine");
    if (!machine.ownerId) throw new ApiFailure("forbidden", "a project manages this machine");
    await hub.disconnectMachine(machine.id);
    if (await retireMachine(database, machine, machine.ownerId))
      await hub.disconnectMachine(machine.id);
    return context.body(null, 204);
  });
  return routes;
}
