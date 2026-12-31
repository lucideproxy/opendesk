import type { Server } from "bun";
import { createApp } from "../../src/app.ts";
import { scryptPasswords } from "../../src/auth/passwords.ts";
import { readConfiguration } from "../../src/configuration.ts";
import type { Database } from "../../src/database/database.ts";
import { createMemoryRateLimiter } from "../../src/limits/memory-limiter.ts";
import type { Mailer } from "../../src/mail/mailer.ts";
import type { SignalingHub } from "../../src/signaling/hub.ts";
import type { Peer } from "../../src/signaling/peers.ts";
import { createRoomServices } from "../../src/signaling/services.ts";
import { systemClock } from "../../src/support/clock.ts";
import { jsonLog, type Log } from "../../src/support/log.ts";
import type { ContractServer, StartServer } from "../contract/index.ts";
import { createBunHub } from "./bun-hub.ts";
import { createTestDatabase } from "./database.ts";

const ADDRESS_HEADER = "x-test-address";
const dashboardFile = Bun.file(new URL("../contract/dashboard/index.html", import.meta.url));

export const startBunServer: StartServer = (environment) => startBunServerWith(environment);

type Overrides = {
  wrapHub?: (hub: SignalingHub) => SignalingHub;
  mailer?: Mailer | null;
  database?: Database;
  log?: Log;
};

export async function startBunServerWith(
  environment: Record<string, string>,
  {
    wrapHub = (hub) => hub,
    mailer = null,
    database = createTestDatabase(),
    log = jsonLog,
  }: Overrides = {},
): Promise<ContractServer> {
  const services = {
    configuration: readConfiguration(environment),
    database,
    limiter: createMemoryRateLimiter(systemClock),
    clock: systemClock,
    log,
  };
  const dashboard = await dashboardFile.text();
  const { hub, websocket } = createBunHub(createRoomServices(services), () => server);
  const app = createApp({
    ...services,
    hub: wrapHub(hub),
    passwords: scryptPasswords,
    mailer,
    clientAddress: (request) => request.headers.get(ADDRESS_HEADER) ?? "unknown",
    dashboard: () =>
      Promise.resolve(new Response(dashboard, { headers: { "content-type": "text/html" } })),
  });
  const server: Server<{ peer: Peer }> = Bun.serve({
    port: 0,
    websocket,
    fetch: async (request) => {
      const response = await app.fetch(request);
      return response.status === 101 ? undefined : response;
    },
  });
  return {
    baseUrl: server.url.href,
    clientHeaders: (address) => ({ [ADDRESS_HEADER]: address }),
    stop: () => server.stop(true),
  };
}
