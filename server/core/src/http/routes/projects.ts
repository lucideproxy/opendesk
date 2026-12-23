import { PublicKey, RegisterProjectRequest } from "@dididesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import {
  deleteProject,
  isProject,
  isProjectOf,
  listProjects,
  MAX_PROJECTS_PER_USER,
  saveProject,
} from "../../store/projects.ts";
import { settleAll } from "../../support/settle.ts";
import { requireKeyProof, requireUser } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { UserEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";
import { readParam } from "../param.ts";

export function projectRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, hub, clock } = dependencies;
  const routes = new Hono<UserEnvironment>();
  routes.use(requireUser(dependencies, auth));

  routes.get("/", async (context) => {
    return context.json(await listProjects(database, context.get("userId")));
  });

  routes.post("/", async (context) => {
    const { proof, name } = await readBody(context, RegisterProjectRequest);
    const key = await requireKeyProof(dependencies, proof);
    const createdAt = clock.now().getTime();
    const userId = context.get("userId");
    const project = await saveProject(database, { key, name, userId, createdAt });
    if (!project) {
      const taken = await isProject(database, key);
      const limit = `an account can have ${MAX_PROJECTS_PER_USER} projects`;
      throw new ApiFailure("conflict", taken ? "this key is registered to someone else" : limit);
    }
    return context.json(project, 201);
  });

  routes.delete("/:key", async (context) => {
    const userId = context.get("userId");
    const key = readParam(context, "key", PublicKey);
    if (!(await isProjectOf(database, userId, key))) {
      throw new ApiFailure("not-found", "no such project");
    }
    const machineIds = await deleteProject(database, userId, key);
    await settleAll(machineIds.map((id) => hub.disconnectMachine(id)));
    return context.body(null, 204);
  });

  return routes;
}
