import type { AppDependencies } from "@opendesk/server";
import * as v from "valibot";
import type { WorkerEnvironment } from "./environment.ts";

const siteverify = "https://challenges.cloudflare.com/turnstile/v0/siteverify";
const Verified = v.object({ success: v.literal(true), hostname: v.string(), action: v.string() });
type Fetch = (url: string, init: RequestInit) => Promise<Response>;

export function turnstile(
  environment: Pick<WorkerEnvironment, "PUBLIC_ORIGIN" | "TURNSTILE_SITE_KEY" | "TURNSTILE_SECRET">,
  send: Fetch = (url, init) => fetch(url, init),
): AppDependencies["turnstile"] {
  const siteKey = environment.TURNSTILE_SITE_KEY?.trim();
  const secret = environment.TURNSTILE_SECRET?.trim();
  if (!siteKey && !secret) return undefined;
  const origin = new URL(environment.PUBLIC_ORIGIN);
  return {
    origin: origin.origin,
    siteKey: siteKey ?? "",
    async verify(action, token, address) {
      if (
        !siteKey ||
        !secret ||
        !token ||
        token.length > 2048 ||
        token.trim() !== token ||
        origin.protocol !== "https:"
      )
        return false;
      try {
        const body = new URLSearchParams({ secret, response: token });
        if (address && address !== "unknown") body.set("remoteip", address);
        const response = await send(siteverify, {
          method: "POST",
          redirect: "manual",
          body,
          signal: AbortSignal.timeout(10000),
        });
        if (!response.ok) {
          await response.body?.cancel();
          return false;
        }
        const reply = v.safeParse(Verified, await response.json());
        return (
          reply.success &&
          reply.output.action === action &&
          reply.output.hostname === origin.hostname
        );
      } catch {
        return false;
      }
    },
  };
}
