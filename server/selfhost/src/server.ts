import {
  createApp,
  createMemoryRateLimiter,
  createRoomServices,
  jsonLog,
  listMachinesWithLeases,
  systemClock,
} from "@opendesk/server";
import { scryptPasswords } from "@opendesk/server/passwords";
import type { Server } from "bun";
import { scheduleCleanup } from "./cleanup-schedule.ts";
import { createClientAddress } from "./client-address.ts";
import { loadDashboard } from "./dashboard.ts";
import { openDatabase } from "./database.ts";
import { createMemoryHub, type SocketData } from "./hub.ts";
import type { Settings } from "./settings.ts";

const MAX_REQUEST_BYTES = 1024 * 1024;

export type RunningServer = { port: number; stop(): Promise<void> };

export async function startServer(settings: Settings): Promise<RunningServer> {
  const dashboard = await loadDashboard(settings.dashboardFolder);
  const { database, close } = openDatabase(settings.databasePath, settings.migrationsFolder);
  const services = {
    configuration: settings.configuration,
    database,
    limiter: createMemoryRateLimiter(systemClock),
    clock: systemClock,
    log: jsonLog,
  };
  const hub = createMemoryHub(createRoomServices(services), () => server, jsonLog);
  const app = createApp({
    ...services,
    hub,
    dashboard,
    passwords: scryptPasswords,
    mailer: null,
    clientAddress: createClientAddress(
      settings.trustedProxies,
      (request) => server.requestIP(request)?.address ?? null,
    ),
  });
  const server: Server<SocketData> = Bun.serve<SocketData>({
    hostname: settings.hostname,
    port: settings.port,
    maxRequestBodySize: MAX_REQUEST_BYTES,
    websocket: hub.websocket,
    async fetch(request) {
      const response = await app.fetch(request);
      return response.status === 101 ? undefined : response;
    },
  });
  hub.resumeLeases(await listMachinesWithLeases(database));
  const stopCleanup = scheduleCleanup({ database, hub }, systemClock, jsonLog);

  return {
    port: server.port ?? settings.port,
    async stop() {
      const drained = server.stop();
      await hub.close();
      await drained;
      await stopCleanup();
      close();
    },
  };
}
