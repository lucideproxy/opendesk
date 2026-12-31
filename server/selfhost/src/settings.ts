import { isIP } from "node:net";
import { resolve } from "node:path";
import type { Route } from "@opendesk/protocol";
import { type Configuration, readConfiguration } from "@opendesk/server";
import { migrationsFolder } from "@opendesk/server/migrations";

export type Subnet = { address: string; prefix: number; family: "ipv4" | "ipv6" };
export type Settings = {
  configuration: Configuration;
  hostname: string;
  port: number;
  databasePath: string;
  dashboardFolder: string;
  brandingFolder: string | null;
  migrationsFolder: string;
  trustedProxies: Subnet[];
};
export type Environment = Record<string, string | undefined>;

const REQUIRED_BY_ROUTE: Record<Route, string[]> = {
  cloudflare: ["TURN_KEY_ID", "TURN_KEY_API_TOKEN"],
  coturn: ["COTURN_URLS", "COTURN_SECRET"],
  direct: [],
};
const DEFAULT_DASHBOARD = resolve(import.meta.dirname, "../../../client/dashboard/dist");

function listOf(text: string | undefined): string[] {
  return (text ?? "")
    .split(",")
    .map((entry) => entry.trim())
    .filter(Boolean);
}

function isRoute(name: string): name is Route {
  return Object.hasOwn(REQUIRED_BY_ROUTE, name);
}

function readRoutes(environment: Environment): Route[] | null {
  if (!environment.OPENDESK_ROUTES) return null;
  const listed = listOf(environment.OPENDESK_ROUTES);
  if (listed.length === 0) throw new Error("OPENDESK_ROUTES lists no route");
  return listed.map((name) => {
    if (!isRoute(name)) {
      throw new Error(`OPENDESK_ROUTES: "${name}" is not one of cloudflare, coturn, direct`);
    }
    const missing = REQUIRED_BY_ROUTE[name].filter((setting) => !environment[setting]);
    if (missing.length > 0) {
      throw new Error(`OPENDESK_ROUTES lists ${name}, but ${missing.join(" and ")} is not set`);
    }
    return name;
  });
}

function readPort(text: string | undefined): number {
  const port = Number(text || "8080");
  if (!Number.isInteger(port) || port < 0 || port > 65_535) {
    throw new Error("PORT must be a whole number up to 65535");
  }
  return port;
}

function readSubnet(entry: string): Subnet {
  const [address = "", length, ...rest] = entry.split("/");
  const version = isIP(address);
  const bits = version === 4 ? 32 : 128;
  const prefix = length === undefined ? bits : Number(length);
  const whole = length !== "" && Number.isInteger(prefix) && prefix >= 0 && prefix <= bits;
  if (version === 0 || rest.length > 0 || !whole) {
    throw new Error(`OPENDESK_TRUSTED_PROXIES: "${entry}" is not an IP address or CIDR range`);
  }
  return { address, prefix, family: version === 4 ? "ipv4" : "ipv6" };
}

export function readSettings(environment: Environment): Settings {
  const routes = readRoutes(environment);
  const configuration = readConfiguration(
    routes ? { ...environment, ROUTES: routes.join(",") } : environment,
  );
  return {
    configuration,
    hostname: environment.HOST || "0.0.0.0",
    port: readPort(environment.PORT),
    databasePath: resolve(environment.OPENDESK_DATABASE || "data/opendesk.sqlite"),
    dashboardFolder: resolve(environment.OPENDESK_DASHBOARD_DIR || DEFAULT_DASHBOARD),
    brandingFolder: environment.OPENDESK_BRANDING_DIR
      ? resolve(environment.OPENDESK_BRANDING_DIR)
      : null,
    migrationsFolder: resolve(environment.OPENDESK_MIGRATIONS_DIR || migrationsFolder),
    trustedProxies: listOf(environment.OPENDESK_TRUSTED_PROXIES).map(readSubnet),
  };
}
