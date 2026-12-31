import { RenameMachineRequest, ReplaceMachineRequest } from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import {
  deleteMachine,
  findMachine,
  isMachineOf,
  listMachines,
  renameMachine,
  toMachine,
} from "../../store/machines.ts";
import { requireActor, requireExpectedUser } from "../authentication.ts";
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

  routes.post("/:id/replace", async (context) => {
    const actor = context.get("actor");
    if (actor.kind !== "user") throw new ApiFailure("forbidden", "sign in with your account");
    const { expectedUserId, previous, hostKey } = await readBody(context, ReplaceMachineRequest);
    requireExpectedUser(expectedUserId, actor.userId);
    const id = context.req.param("id");
    if (id === previous.id) throw new ApiFailure("bad-request", "choose two different entries");
    const [old, current] = await Promise.all([
      findMachine(database, previous.id),
      findMachine(database, id),
    ]);
    if (old?.ownerId !== actor.userId || current?.ownerId !== actor.userId) {
      throw new ApiFailure("not-found", "no such machine");
    }
    const changed = new ApiFailure("conflict", "The computers changed. Review them in Machines.");
    if (
      old.hostKey !== previous.hostKey ||
      old.name !== previous.name ||
      old.lastSeenAt !== previous.lastSeenAt ||
      current.hostKey !== hostKey ||
      old.platform !== current.platform ||
      old.createdAt > current.createdAt
    )
      throw changed;
    const online = await hub.onlineMachines([old.id, current.id]);
    if (online.has(old.id)) throw changed;
    if (current.lastSeenAt === null || !online.has(current.id)) {
      return context.json({ status: "waiting" }, 202);
    }
    if (!(await deleteMachine(database, actor, old.id, { previous: old, current }))) throw changed;
    await hub.disconnectMachine(old.id);
    return context.json({ status: "replaced" });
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
