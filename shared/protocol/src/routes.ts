import * as v from "valibot";

export const Route = v.picklist(["cloudflare", "coturn", "direct"]);
export type Route = v.InferOutput<typeof Route>;

export const DEFAULT_ROUTES: readonly Route[] = ["direct", "cloudflare", "coturn"];
export const DEFAULT_ROUTE_TIMEOUT_MS = 4000;

export const IceServer = v.object({
  urls: v.array(v.pipe(v.string(), v.regex(/^(stun|stuns|turn|turns):/))),
  username: v.optional(v.string()),
  credential: v.optional(v.string()),
});
export type IceServer = v.InferOutput<typeof IceServer>;

export const MAX_ICE_URLS = 16;
export const IceServers = v.pipe(
  v.array(IceServer),
  v.maxLength(MAX_ICE_URLS),
  v.check(
    (servers) => servers.reduce((total, { urls }) => total + urls.length, 0) <= MAX_ICE_URLS,
    "too many ICE server addresses",
  ),
);

export function isRelayRoute(route: Route): boolean {
  return route !== "direct";
}
