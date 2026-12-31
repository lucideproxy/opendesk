import { cleanUp, createApp } from "@opendesk/server";
import { scryptPasswords } from "@opendesk/server/passwords";
import { serveDashboard } from "./dashboard.ts";
import { createDurableHub } from "./durable-hub.ts";
import type { WorkerEnvironment } from "./environment.ts";
import { createMailer } from "./mailer.ts";
import { createServices } from "./services.ts";
import { belongsToSite, redirectToPublicOrigin } from "./site.ts";
import { turnUsage } from "./turn-usage-provider.ts";
import { turnstile } from "./turnstile.ts";

export { MachineRoom } from "./machine-room.ts";

export default {
  async fetch(request, environment) {
    const url = new URL(request.url);
    const previous = environment.PREVIOUS_ORIGIN;
    const usePrevious = previous && previous === `https://${url.host}`;
    const services = createServices(
      environment,
      usePrevious ? previous : environment.PUBLIC_ORIGIN,
    );
    const redirect = redirectToPublicOrigin(url, services.configuration.publicOrigin);
    if (redirect) return redirect;
    if (environment.SITE && belongsToSite(url.pathname)) return environment.SITE.fetch(request);
    const app = createApp({
      ...services,
      turnstile: turnstile(environment),
      turnUsage: turnUsage(environment),
      relayProtection: environment.RELAY_ABUSE_PROTECTION === "on",
      hub: createDurableHub(environment),
      passwords: scryptPasswords,
      mailer: createMailer(environment, services.configuration, services.log),
      clientAddress: ({ headers }) => headers.get("cf-connecting-ip") ?? "unknown",
      dashboard: (dashboardRequest) => serveDashboard(environment.ASSETS, dashboardRequest),
    });
    return app.fetch(request);
  },
  async scheduled(controller, environment) {
    const { database } = createServices(environment);
    const hub = createDurableHub(environment);
    await cleanUp({ database, hub }, new Date(controller.scheduledTime));
  },
} satisfies ExportedHandler<WorkerEnvironment>;
