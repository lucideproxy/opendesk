import {
  type BrandAssets,
  createApp,
  createMemoryRateLimiter,
  createRoomServices,
  jsonLog,
  listMachinesWithLeases,
  type Mailer,
  systemClock,
} from "@opendesk/server";
import { scryptPasswords } from "@opendesk/server/passwords";
import type { Server } from "bun";
import { loadBrandAssets } from "./brand-assets.ts";
import { scheduleCleanup } from "./cleanup-schedule.ts";
import { createClientAddress } from "./client-address.ts";
import { loadDashboard } from "./dashboard.ts";
import { type OpenDatabase, openDatabase } from "./database.ts";
import { createMemoryHub, type SocketData } from "./hub.ts";
import type { Settings } from "./settings.ts";

const MAX_REQUEST_BYTES = 1024 * 1024;

export type RunningServer = { port: number; stop(): Promise<void> };

type RequestHandler = (request: Request) => Response | Promise<Response>;
export type ServerOptions = {
  dashboard?: RequestHandler;
  application?: RequestHandler;
  mailer?: Mailer;
};

export async function startServer(
  settings: Settings,
  options: ServerOptions = {},
): Promise<RunningServer> {
  const brandAssets = await loadBrandAssets(settings.brandingFolder);
  const { name } = settings.configuration;
  const dashboard =
    options.dashboard ??
    (await loadDashboard(settings.dashboardFolder, { name, assets: brandAssets }));
  const storage = openDatabase(settings.databasePath, settings.migrationsFolder);
  try {
    const machines = await listMachinesWithLeases(storage.database);
    return listen(settings, { ...options, dashboard }, storage, machines, brandAssets);
  } catch (error) {
    storage.close();
    throw error;
  }
}

function listen(
  settings: Settings,
  { dashboard, application, mailer }: ServerOptions & { dashboard: RequestHandler },
  { database, close }: OpenDatabase,
  machines: string[],
  brandAssets: BrandAssets,
): RunningServer {
  const services = {
    configuration: settings.configuration,
    database,
    limiter: createMemoryRateLimiter(systemClock),
    clock: systemClock,
    log: jsonLog,
  };
  const hub = createMemoryHub(createRoomServices(services), () => server, jsonLog);
  const app = createApp(
    {
      ...services,
      hub,
      brandAssets,
      dashboard: (request) => Promise.resolve(dashboard(request)),
      passwords: scryptPasswords,
      mailer: mailer ?? null,
      clientAddress: createClientAddress(
        settings.trustedProxies,
        (request) => server.requestIP(request)?.address ?? null,
      ),
    },
    application,
  );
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
  hub.resumeLeases(machines);
  const stopCleanup = scheduleCleanup({ database, hub }, systemClock, jsonLog);

  async function shutDown() {
    const drained = server.stop();
    await hub.close();
    await drained;
    await stopCleanup();
    close();
  }

  let stopping: Promise<void> | undefined;
  return {
    port: server.port ?? settings.port,
    stop() {
      stopping ??= shutDown();
      return stopping;
    },
  };
}
