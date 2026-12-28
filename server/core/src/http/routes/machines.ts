import { RenameMachineRequest } from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import {
  deleteMachine,
  isMachineOf,
  listMachines,
  renameMachine,
  toMachine,
} from "../../store/machines.ts";
import { requireActor } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { ActorEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";

export function machineRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, hub } = dependencies;
  const routes = new Hono<ActorEnvironment>();
  routes.use(requireActor(dependencies, auth));

  routes.get("/", async (context) => {
    const records = await listMachines(database, context.get("actor"));
    const online = await hub.onlineMachines(records.map((record) => record.id));
    return context.json(records.map((record) => toMachine(record, online.has(record.id))));
  });

  routes.patch("/:id", async (context) => {
    const { name } = await readBody(context, RenameMachineRequest);
    const id = context.req.param("id");
    const record = await renameMachine(database, context.get("actor"), id, name);
    if (!record) throw new ApiFailure("not-found", "no such machine");
    const online = await hub.onlineMachines([id]);
    return context.json(toMachine(record, online.has(id)));
  });

  routes.delete("/:id", async (context) => {
    const id = context.req.param("id");
    const actor = context.get("actor");
    if (!(await isMachineOf(database, actor, id))) {
      throw new ApiFailure("not-found", "no such machine");
    }
    await hub.disconnectMachine(id);
    await deleteMachine(database, actor, id);
    await hub.disconnectMachine(id);
    return context.body(null, 204);
  });

  routes.delete("/:id/sessions", async (context) => {
    const id = context.req.param("id");
    if (!(await isMachineOf(database, context.get("actor"), id))) {
      throw new ApiFailure("not-found", "no such machine");
    }
    await hub.endSessions(id);
    return context.body(null, 204);
  });

  return routes;
}
