import {
  type Branding,
  DEFAULT_ROUTE_TIMEOUT_MS,
  DEFAULT_ROUTES,
  HexColor,
  MachineName,
  MAX_ICE_URLS,
  Route,
} from "@opendesk/protocol";
import * as v from "valibot";
import type { RelayPeriod } from "./ice/relay-period.ts";
import { isContactLink, isPublicLink, resolveLink } from "./public-link.ts";
import { SIGNUP_MODES, type SignupMode } from "./auth/signup.ts";
import { SECURITY_EVENT_MODES, type SecurityEventMode } from "./support/security-events.ts";

const DEFAULT_STUN_URL = "stun:stun.cloudflare.com:3478";
const DAY_SECONDS = 86_400;
const MAX_URLS_PER_LIST = MAX_ICE_URLS / 2;

function integerBetween(minimum: number, maximum: number) {
  return v.pipe(
    v.string(),
    v.regex(/^\d+$/, "must be a whole number"),
    v.transform(Number),
    v.minValue(minimum),
    v.maxValue(maximum),
  );
}

function listOf<const S extends v.GenericSchema<string, string>>(item: S) {
  return v.pipe(
    v.string(),
    v.transform((text) =>
      text
        .split(",")
        .map((entry) => entry.trim())
        .filter(Boolean),
    ),
    v.array(item),
    v.minLength(1),
  );
}

function urlList<const S extends v.GenericSchema<string, string>>(item: S) {
  return v.pipe(listOf(item), v.maxLength(MAX_URLS_PER_LIST));
}

function isWebOrigin(text: string): boolean {
  if (!URL.canParse(text)) return false;
  const url = new URL(text);
  return /^https?:$/.test(url.protocol) && url.href === `${url.origin}/`;
}

const Origin = v.pipe(
  v.string(),
  v.check(isWebOrigin),
  v.transform((text) => new URL(text).origin),
);
const TurnUrl = v.pipe(v.string(), v.regex(/^turns?:/, "must start with turn: or turns:"));
const StunUrl = v.pipe(v.string(), v.regex(/^stuns?:/, "must start with stun: or stuns:"));

const PublicLink = v.pipe(v.string(), v.check(isPublicLink));

const Environment = v.object({
  SERVER_NAME: v.optional(MachineName, "OpenDesk"),
  ACCENT_COLOR: v.optional(HexColor),
  HELP_URL: v.optional(v.pipe(v.string(), v.check(isContactLink))),
  MAC_DOWNLOAD_URL: v.optional(PublicLink),
  WINDOWS_DOWNLOAD_URL: v.optional(PublicLink),
  PUBLIC_ORIGIN: Origin,
  AUTH_SECRET: v.pipe(v.string(), v.minLength(32)),
  SIGNUP: v.optional(v.picklist(SIGNUP_MODES), "first"),
  ROUTES: v.optional(listOf(Route)),
  ROUTE_TIMEOUT_MS: v.optional(integerBetween(500, 60_000)),
  TURN_KEY_ID: v.optional(v.string()),
  TURN_KEY_API_TOKEN: v.optional(v.string()),
  COTURN_URLS: v.optional(urlList(TurnUrl)),
  COTURN_SECRET: v.optional(v.string()),
  STUN_URLS: v.optional(urlList(StunUrl), DEFAULT_STUN_URL),
  RELAY_TTL_SECONDS: v.optional(integerBetween(60, 2 * DAY_SECONDS)),
  RELAY_MINUTES_PER_DAY: v.optional(integerBetween(1, 1_000_000)),
  RELAY_TOTAL_MINUTES_PER_DAY: v.optional(integerBetween(1, 1_000_000)),
  RELAY_MINUTES_PER_MONTH: v.optional(integerBetween(1, 1_000_000)),
  RELAY_TOTAL_MINUTES_PER_MONTH: v.optional(integerBetween(1, 1_000_000)),
  SECURITY_EVENTS: v.optional(v.picklist(SECURITY_EVENT_MODES), "off"),
});
type Environment = v.InferOutput<typeof Environment>;

export type CloudflareTurn = { keyId: string; apiToken: string };
export type Coturn = { urls: string[]; secret: string };
export type RelayBudget = {
  period: RelayPeriod;
  accountSeconds: number;
  totalSeconds: number | null;
};
export type Configuration = {
  name: string;
  branding: Omit<Branding, "logo">;
  publicOrigin: string;
  authSecret: string;
  signup: SignupMode;
  routes: Route[];
  routeTimeoutMs: number;
  cloudflare: CloudflareTurn | null;
  coturn: Coturn | null;
  stunUrls: string[];
  relayTtlSeconds: number;
  relayBudget: RelayBudget | null;
  securityEvents: SecurityEventMode;
};

function readCloudflare(environment: Environment): CloudflareTurn | null {
  const { TURN_KEY_ID: keyId, TURN_KEY_API_TOKEN: apiToken } = environment;
  if (!keyId && !apiToken) return null;
  if (!keyId || !apiToken)
    throw new Error("set both TURN_KEY_ID and TURN_KEY_API_TOKEN, or neither");
  return { keyId, apiToken };
}

function readCoturn(environment: Environment): Coturn | null {
  const { COTURN_URLS: urls, COTURN_SECRET: secret } = environment;
  if (!urls && !secret) return null;
  if (!urls || !secret) throw new Error("set both COTURN_URLS and COTURN_SECRET, or neither");
  return { urls, secret };
}

function readRelayBudget(environment: Environment): RelayBudget | null {
  const budgets = (["DAY", "MONTH"] as const).flatMap((unit) => {
    const account = environment[`RELAY_MINUTES_PER_${unit}`];
    const total = environment[`RELAY_TOTAL_MINUTES_PER_${unit}`];
    if (account === undefined && total === undefined) return [];
    if (account === undefined || (total !== undefined && account >= total)) {
      throw new Error(
        `RELAY_TOTAL_MINUTES_PER_${unit} requires a smaller RELAY_MINUTES_PER_${unit}`,
      );
    }
    return {
      period: unit === "DAY" ? ("day" as const) : ("month" as const),
      accountSeconds: account * 60,
      totalSeconds: total === undefined ? null : total * 60,
    };
  });
  if (budgets.length > 1) {
    throw new Error("set relay limits per day (RELAY_*_PER_DAY) or per month, not both");
  }
  return budgets[0] ?? null;
}

function readBranding(environment: Environment): Configuration["branding"] {
  const link = (text: string | undefined) =>
    text === undefined ? null : resolveLink(text, environment.PUBLIC_ORIGIN);
  return {
    accent: environment.ACCENT_COLOR ?? null,
    helpUrl: link(environment.HELP_URL),
    downloads: {
      mac: link(environment.MAC_DOWNLOAD_URL),
      windows: link(environment.WINDOWS_DOWNLOAD_URL),
    },
  };
}

const LINK_FORMAT = "must be an https:// address without credentials, or a path such as /files/app";
const URL_LIMIT = `takes between 1 and ${MAX_URLS_PER_LIST} comma-separated URLs`;
const EXPECTED: Partial<Record<string, string>> = {
  PUBLIC_ORIGIN:
    "must be only a scheme and host, such as https://desk.example.com, with no path, query or credentials (with Docker Compose, set DOMAIN to the bare host name)",
  SERVER_NAME: "must be 1 to 64 characters without line breaks",
  ACCENT_COLOR: "must be a # and six hex digits, such as #2f6bff",
  HELP_URL: `${LINK_FORMAT}, or a mailto: address`,
  MAC_DOWNLOAD_URL: LINK_FORMAT,
  WINDOWS_DOWNLOAD_URL: LINK_FORMAT,
  COTURN_URLS: URL_LIMIT,
  STUN_URLS: URL_LIMIT,
  SECURITY_EVENTS: "must be off, hashed or ip",
};

function parseEnvironment(source: Record<string, unknown>): Environment {
  const present = Object.fromEntries(Object.entries(source).filter(([, value]) => value !== ""));
  const result = v.safeParse(Environment, present);
  if (result.success) return result.output;
  const problems = result.issues.map((issue) => {
    const setting = v.getDotPath(issue) ?? "environment";
    const expected = issue.input === undefined ? undefined : EXPECTED[setting];
    return `${setting} ${expected ?? "is missing or invalid"}`;
  });
  throw new Error(`invalid server configuration: ${[...new Set(problems)].join(", ")}`);
}

export function readConfiguration(source: Record<string, unknown>): Configuration {
  const environment = parseEnvironment(source);
  const cloudflare = readCloudflare(environment);
  const coturn = readCoturn(environment);
  const relayBudget = readRelayBudget(environment);
  const maxTtl =
    relayBudget && relayBudget.totalSeconds !== null
      ? Math.min(600, relayBudget.accountSeconds)
      : 2 * DAY_SECONDS;
  const relayTtlSeconds = environment.RELAY_TTL_SECONDS ?? Math.min(DAY_SECONDS, maxTtl);
  if (relayTtlSeconds > maxTtl) {
    throw new Error(`RELAY_TTL_SECONDS must be at most ${maxTtl} with a shared relay budget`);
  }
  const available: Record<Route, boolean> = {
    cloudflare: cloudflare !== null,
    coturn: coturn !== null,
    direct: true,
  };
  const wanted = new Set(environment.ROUTES ?? DEFAULT_ROUTES);
  const routes = [...wanted].filter((route) => available[route]);
  if (routes.length === 0) throw new Error("none of the listed ROUTES is configured");
  return {
    name: environment.SERVER_NAME,
    branding: readBranding(environment),
    publicOrigin: environment.PUBLIC_ORIGIN,
    authSecret: environment.AUTH_SECRET,
    signup: environment.SIGNUP,
    routes,
    routeTimeoutMs: environment.ROUTE_TIMEOUT_MS ?? DEFAULT_ROUTE_TIMEOUT_MS,
    cloudflare,
    coturn,
    stunUrls: environment.STUN_URLS,
    relayTtlSeconds,
    relayBudget,
    securityEvents: environment.SECURITY_EVENTS,
  };
}
