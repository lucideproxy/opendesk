import { Hono } from "hono";
import { bodyLimit } from "hono/body-limit";
import type { AppEnvironment } from "./http/environment.ts";
import { requireSameOrigin } from "./http/guards.ts";
import { securityHeaders } from "./http/security-headers.ts";
import { type MachineRouteDependencies, machineRoutes } from "./routes/machines.ts";
import { sessionRoutes } from "./routes/session.ts";
import type { WebAssets } from "./web-assets.ts";

const MAX_BODY_BYTES = 4096;

export type AppDependencies = MachineRouteDependencies & { assets: WebAssets };

export function createApp(dependencies: AppDependencies) {
  const { config, sessions, assets } = dependencies;
  const app = new Hono<AppEnvironment>();

  app.use(securityHeaders(config.didiDeskOrigin));
  app.use("/api/*", requireSameOrigin(config.appOrigin), bodyLimit({ maxSize: MAX_BODY_BYTES }));
  app.route("/api", sessionRoutes(config, sessions));
  app.route("/api/machines", machineRoutes(dependencies));
  for (const [path, { body, type }] of Object.entries(assets)) {
    app.get(path, (context) => context.body(body, 200, { "content-type": type }));
  }
  return app;
}
