import { BrowserRegistration, PublicKey } from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import { signOutBrowser } from "../../auth/browser-access.ts";
import { listDevices, MAX_DEVICES_PER_USER, saveDevice } from "../../store/devices.ts";
import { requireExpectedUser, requireKeyProof, requireUser } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { UserEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";
import { readParam } from "../param.ts";

export function deviceRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, clock } = dependencies;
  const routes = new Hono<UserEnvironment>();
  routes.use(requireUser(dependencies, auth));

  routes.get("/", async (context) => {
    return context.json(await listDevices(database, context.get("userId"), clock.now()));
  });

  routes.post("/", async (context) => {
    const registration = await readBody(context, BrowserRegistration);
    requireExpectedUser(registration.expectedUserId, context.get("userId"));
    const { proof, label } = "device" in registration ? registration.device : registration;
    const key = await requireKeyProof(dependencies, proof);
    const createdAt = clock.now().getTime();
    const sessionId = context.get("sessionId");
    const device = await saveDevice(database, { key, label, sessionId, createdAt });
    if (!device) {
      throw new ApiFailure("conflict", `an account can have ${MAX_DEVICES_PER_USER} devices`);
    }
    return context.json(device, 201);
  });

  routes.delete("/:key", async (context) => {
    const userId = context.get("userId");
    const key = readParam(context, "key", PublicKey);
    const signedOut = await signOutBrowser(dependencies, { userId, key });
    if (!signedOut) throw new ApiFailure("not-found", "no such device");
    return context.body(null, 204);
  });

  return routes;
}
