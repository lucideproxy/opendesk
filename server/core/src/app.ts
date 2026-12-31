import type { ServerConfig } from "@opendesk/protocol";
import { Hono } from "hono";
import { AUTH_PATH, createAuth } from "./auth/auth.ts";
import { isSignupOpen } from "./auth/signup.ts";
import { requireSameOrigin } from "./http/authentication.ts";
import { limitBody } from "./http/body.ts";
import type { AppDependencies } from "./http/dependencies.ts";
import type { AppEnvironment } from "./http/environment.ts";
import { rememberBrowser } from "./http/relay-protection.ts";
import { ApiFailure } from "./http/failure.ts";
import { authRoutes } from "./http/routes/auth.ts";
import {
  brandAssetUrl,
  BRANDING_PATH,
  brandingRoutes,
  NO_BRAND_ASSETS,
} from "./http/routes/branding.ts";
import { deviceRoutes } from "./http/routes/devices.ts";
import { machineRoutes } from "./http/routes/machines.ts";
import { pairingRoutes } from "./http/routes/pairings.ts";
import { projectRoutes } from "./http/routes/projects.ts";
import { RETIRE_PATH, retireRoutes } from "./http/routes/retire.ts";
import { signalRoutes } from "./http/routes/signal.ts";
import { usageRoutes } from "./http/routes/usage.ts";
import { securityHeaders } from "./http/security-headers.ts";
import { addressBucket } from "./limits/address.ts";
import { withViewerAddress } from "./signaling/viewer-address.ts";
import { describeError } from "./support/log.ts";
import { createSecurityEvents } from "./support/security-events.ts";

export function createApp(
  dependencies: AppDependencies,
  application?: (request: Request) => Response | Promise<Response>,
) {
  const { configuration, database, clientAddress, dashboard, mailer, log } = dependencies;
  const { brandAssets = NO_BRAND_ASSETS } = dependencies;
  const auth = createAuth(dependencies);
  const events = createSecurityEvents(dependencies);
  const signalingHub = withViewerAddress(dependencies.hub, events, clientAddress);
  const app = new Hono<AppEnvironment>();

  const challenge = dependencies.turnstile;
  const signInOrigin =
    challenge && challenge.origin !== configuration.publicOrigin ? challenge.origin : undefined;
  app.use(securityHeaders(configuration.publicOrigin, !!challenge && !signInOrigin));
  app.use("/api/*", async (context, next) => {
    context.set("address", addressBucket(clientAddress(context.req.raw)));
    await next();
  });
  app.use("/api/*", limitBody);

  app.get("/api/health", (context) => context.json({ status: "ok" }));
  app.get("/api/config", async (context) => {
    const { name, routes } = configuration;
    if (dependencies.relayProtection && !signInOrigin) rememberBrowser(context);
    const branding = { ...configuration.branding, logo: brandAssetUrl("logo", brandAssets) };
    const signup = await isSignupOpen(database, configuration.signup);
    const { securityEvents, relayBudget } = configuration;
    const response: ServerConfig = {
      name,
      routes,
      signup: !signInOrigin && signup,
      ...(signInOrigin ? { signInOrigin } : challenge && { turnstileSiteKey: challenge.siteKey }),
      email: mailer !== null,
      ...(dependencies.relayProtection && !signInOrigin && { relayProtection: true }),
      branding,
      ...(securityEvents !== "off" && { securityEvents }),
      ...((relayBudget || dependencies.turnUsage) && { relayMetered: true }),
    };
    return context.json(response);
  });
  app.route(AUTH_PATH, authRoutes(dependencies, auth, events));
  app.route("/api/pairings", pairingRoutes(dependencies, auth));
  app.route("/api/machines", machineRoutes(dependencies, auth));
  app.route("/api/usage", usageRoutes(dependencies, auth));
  app.route("/api/devices", deviceRoutes(dependencies, auth));
  app.route("/api/projects", projectRoutes(dependencies, auth));
  app.route("/api/signal", signalRoutes({ ...dependencies, hub: signalingHub }));
  app.route(RETIRE_PATH, retireRoutes(dependencies));
  app.all("/api/*", () => {
    throw new ApiFailure("not-found", "no such endpoint");
  });
  if (application) {
    app.all("/app/*", requireSameOrigin(configuration.publicOrigin), (context) =>
      application(context.req.raw),
    );
  }
  app.route(BRANDING_PATH, brandingRoutes(brandAssets));
  app.on(["GET", "HEAD"], "/*", (context) => dashboard(context.req.raw));

  app.notFound(() => new ApiFailure("not-found", "not found").toResponse());
  app.onError((error) => {
    if (error instanceof ApiFailure) return error.toResponse();
    log({ level: "error", message: "request failed", error: describeError(error) });
    return new ApiFailure("internal", "the server failed").toResponse();
  });
  return app;
}
