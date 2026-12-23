import { IceServers } from "@dididesk/protocol";
import * as v from "valibot";
import type { CloudflareTurn } from "../configuration.ts";
import type { IceProvider } from "./provider.ts";

const API = "https://rtc.live.cloudflare.com/v1/turn/keys";
const REQUEST_TIMEOUT_MS = 2500;
const Credentials = v.object({ iceServers: v.pipe(IceServers, v.minLength(1)) });

export type Fetch = (url: string, init: RequestInit) => Promise<Response>;

export function createCloudflareProvider(
  turn: CloudflareTurn,
  ttlSeconds: number,
  send: Fetch = (url, init) => fetch(url, init),
): IceProvider {
  const credentials = `${API}/${encodeURIComponent(turn.keyId)}/credentials`;

  async function post(path: string, body?: unknown): Promise<Response> {
    const response = await send(`${credentials}/${path}`, {
      method: "POST",
      headers: { authorization: `Bearer ${turn.apiToken}`, "content-type": "application/json" },
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
    if (response.ok) return response;
    await response.body?.cancel();
    throw new Error(`Cloudflare TURN answered ${response.status}`);
  }

  return {
    lifetimeSeconds: ttlSeconds,
    async issue(userHash) {
      const response = await post("generate-ice-servers", {
        ttl: ttlSeconds,
        customIdentifier: userHash,
      });
      const result = v.safeParse(Credentials, await response.json());
      if (!result.success) throw new Error("Cloudflare TURN sent an unexpected response");
      const { iceServers } = result.output;
      const relay = iceServers.find((server) => server.username && server.credential);
      if (!relay?.username) throw new Error("Cloudflare TURN sent no relay credentials");
      return { iceServers, revocation: relay.username };
    },
    async revoke(username) {
      const response = await post(`${encodeURIComponent(username)}/revoke`);
      await response.body?.cancel();
    },
  };
}
