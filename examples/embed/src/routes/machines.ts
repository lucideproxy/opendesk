import { type ErrorCode, OpenDeskError } from "@opendesk/client/server";
import { Hono } from "hono";
import type { Config } from "../config.ts";
import { signViewerGrant } from "../grant.ts";
import type { AppEnvironment } from "../http/environment.ts";
import { readBody, requirePaidPlan, requireUser } from "../http/guards.ts";
import { pairMachine, unpairMachine } from "../machines/opendesk.ts";
import type { MachineStore } from "../machines/store.ts";
import type { Sessions } from "../sessions.ts";
import { GrantRequestBody, type Machine, PairRequest } from "../shared/api.ts";

const PAIRING_FAILURES: Partial<Record<ErrorCode, 400 | 404 | 409 | 410 | 422 | 429>> = {
  "invalid-code": 400,
  "pairing-not-found": 404,
  "pairing-claimed": 409,
  "pairing-expired": 410,
  "proof-failed": 422,
  "rate-limited": 429,
};

export type MachineRouteDependencies = {
  config: Config;
  machines: MachineStore;
  sessions: Sessions;
};

async function saveOrUnpair(
  { config, machines }: Pick<MachineRouteDependencies, "config" | "machines">,
  userId: string,
  machine: Machine,
): Promise<void> {
  try {
    machines.save(userId, machine);
  } catch (error) {
    await unpairMachine(config, userId, machine.machineId).catch((cause: unknown) =>
      console.error("unpairing failed", cause),
    );
    throw error;
  }
}

export function machineRoutes({ config, machines, sessions }: MachineRouteDependencies) {
  const routes = new Hono<AppEnvironment>();
  routes.use(requireUser(sessions));

  routes.get("/", (context) => context.json(machines.list(context.get("user").id)));

  routes.post("/", requirePaidPlan, async (context) => {
    const request = await readBody(context, PairRequest);
    if (!request) return context.json({ error: "Enter the pairing code" }, 400);
    const userId = context.get("user").id;
    try {
      const machine = await pairMachine(config, userId, request.code);
      await saveOrUnpair({ config, machines }, userId, machine);
      return context.json(machine, 201);
    } catch (error) {
      const status = error instanceof OpenDeskError ? PAIRING_FAILURES[error.code] : undefined;
      if (!(error instanceof OpenDeskError) || status === undefined) {
        console.error("pairing failed", error);
        return context.json({ error: "Pairing is not working right now" }, 502);
      }
      return context.json({ error: error.message }, status);
    }
  });

  routes.post("/:machineId/grant", requirePaidPlan, async (context) => {
    const userId = context.get("user").id;
    const machineId = context.req.param("machineId");
    if (!machines.owns(userId, machineId)) {
      return context.json({ error: "No such computer" }, 404);
    }
    const request = await readBody(context, GrantRequestBody);
    if (!request) return context.json({ error: "A viewer key and access are required" }, 400);
    const grant = await signViewerGrant(config.projectKey, { userId, machineId, ...request });
    return context.json({ grant });
  });

  routes.delete("/:machineId", async (context) => {
    const userId = context.get("user").id;
    const machineId = context.req.param("machineId");
    if (!machines.owns(userId, machineId)) {
      return context.json({ error: "No such computer" }, 404);
    }
    await unpairMachine(config, userId, machineId);
    machines.remove(userId, machineId);
    return context.body(null, 204);
  });

  return routes;
}
