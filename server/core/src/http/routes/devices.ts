import { PublicKey, RegisterDeviceRequest } from "@dididesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import {
  deleteDevice,
  listDevices,
  MAX_DEVICES_PER_USER,
  saveDevice,
} from "../../store/devices.ts";
import { listMachines } from "../../store/machines.ts";
import { settleAll } from "../../support/settle.ts";
import { requireKeyProof, requireUser } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { UserEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";
import { readParam } from "../param.ts";

export function deviceRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, hub, clock } = dependencies;
  const routes = new Hono<UserEnvironment>();
  routes.use(requireUser(dependencies, auth));

  routes.get("/", async (context) => {
    return context.json(await listDevices(database, context.get("userId")));
  });

  routes.post("/", async (context) => {
    const { proof, label } = await readBody(context, RegisterDeviceRequest);
    const key = await requireKeyProof(dependencies, proof);
    const createdAt = clock.now().getTime();
    const userId = context.get("userId");
    const device = await saveDevice(database, { key, label, userId, createdAt });
    if (!device) {
      throw new ApiFailure("conflict", `an account can have ${MAX_DEVICES_PER_USER} devices`);
    }
    return context.json(device, 201);
  });

  routes.delete("/:key", async (context) => {
    const userId = context.get("userId");
    const key = readParam(context, "key", PublicKey);
    const deleted = await deleteDevice(database, userId, key);
    const machines = await listMachines(database, { kind: "user", userId });
    await settleAll(machines.map((machine) => hub.disconnectIssuer(machine.id, key)));
    if (!deleted) throw new ApiFailure("not-found", "no such device");
    return context.body(null, 204);
  });

  return routes;
}
