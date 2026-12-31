import { FORM_FACTOR_HEADER, readFormFactor, readSignalingToken } from "@opendesk/protocol";
import { Hono } from "hono";
import { admit } from "../../signaling/admission.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { AppEnvironment } from "../environment.ts";
import { relayGuardKeys } from "../relay-protection.ts";
import { ApiFailure } from "../failure.ts";

export function signalRoutes({
  configuration,
  database,
  clock,
  hub,
  relayProtection,
}: AppDependencies) {
  const { publicOrigin } = configuration;
  const routes = new Hono<AppEnvironment>();
  routes.get("/:machineId", async (context) => {
    const peer = await admit(
      { database, clock, publicOrigin },
      {
        machineId: context.req.param("machineId"),
        role: context.req.query("role"),
        token: readSignalingToken(context.req.header("sec-websocket-protocol")),
        formFactor: readFormFactor(context.req.header(FORM_FACTOR_HEADER)),
      },
    );
    if (context.req.header("upgrade")?.toLowerCase() !== "websocket") {
      throw new ApiFailure("bad-request", "this endpoint needs a WebSocket upgrade");
    }
    if (peer.role === "viewer" && relayProtection)
      peer.guardKeys = await relayGuardKeys(context, configuration.authSecret);
    return hub.connect(context.req.raw, peer);
  });
  return routes;
}
