import { randomBytes } from "node:crypto";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { Route } from "@opendesk/protocol";
import type { FakeCloudflare } from "./fake-cloudflare.ts";
import { freePort } from "./network.ts";
import { startSelfhost } from "./server-selfhost.ts";
import { startWorker } from "./server-worker.ts";
import type { TurnRelay } from "./turn.ts";

export type ServerOptions = {
  directory: string;
  routes: Route[];
  routeTimeoutMs?: number;
  coturn?: TurnRelay;
  cloudflare?: FakeCloudflare;
  dashboard?: string;
  openSignup?: boolean;
};

export type ServerLaunch = {
  directory: string;
  port: number;
  environment: Record<string, string>;
  dashboard: string;
  cloudflareApi: string | null;
};

export type RunningServer = { origin: string; logs(): string; stop(): Promise<void> };

const UNUSED_STUN = "stun:127.0.0.1:9";

function environment(origin: string, options: ServerOptions): Record<string, string> {
  const { routes, routeTimeoutMs, coturn, cloudflare, openSignup } = options;
  return {
    SERVER_NAME: "OpenDesk end to end",
    PUBLIC_ORIGIN: origin,
    AUTH_SECRET: randomBytes(32).toString("base64url"),
    ROUTES: routes.join(","),
    STUN_URLS: UNUSED_STUN,
    ...(openSignup && { SIGNUP: "open" }),
    ...(routeTimeoutMs && { ROUTE_TIMEOUT_MS: String(routeTimeoutMs) }),
    ...(coturn && { COTURN_URLS: coturn.url, COTURN_SECRET: coturn.secret }),
    ...(cloudflare && { TURN_KEY_ID: "e2e-key", TURN_KEY_API_TOKEN: "e2e-not-a-real-token" }),
  };
}

async function placeholderDashboard(directory: string): Promise<string> {
  const dashboard = join(directory, "dashboard");
  await mkdir(dashboard);
  await writeFile(join(dashboard, "index.html"), "<!doctype html><title>OpenDesk</title>");
  return dashboard;
}

export async function startServer(options: ServerOptions): Promise<RunningServer> {
  const port = await freePort();
  const dashboard = options.dashboard ?? (await placeholderDashboard(options.directory));
  const launch: ServerLaunch = {
    directory: options.directory,
    port,
    environment: environment(`http://127.0.0.1:${port}`, options),
    dashboard,
    cloudflareApi: options.cloudflare?.url ?? null,
  };
  const kind = process.env.OPENDESK_E2E_SERVER ?? "worker";
  return kind === "selfhost" ? startSelfhost(launch) : startWorker(launch);
}
