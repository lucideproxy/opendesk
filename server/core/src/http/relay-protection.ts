import type { Context } from "hono";
import { getCookie, setCookie } from "hono/cookie";
import { encodeBase64Url, randomBase64Url } from "../support/secrets.ts";
import type { AppEnvironment } from "./environment.ts";

const cookieName = "__Host-opendesk-relay";
const encoder = new TextEncoder();
function browserId(context: Context<AppEnvironment>) {
  const value = getCookie(context, cookieName);
  return value && /^[a-zA-Z0-9_-]{43}$/.test(value) ? value : null;
}

export function rememberBrowser(context: Context<AppEnvironment>) {
  if (browserId(context)) return;
  setCookie(context, cookieName, randomBase64Url(32), {
    httpOnly: true,
    secure: true,
    path: "/",
    sameSite: "Strict",
    maxAge: 86400,
  });
}

export async function protectionKey(secret: string, scope: string, value: string) {
  const key = await crypto.subtle.importKey(
    "raw",
    encoder.encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const signature = await crypto.subtle.sign(
    "HMAC",
    key,
    encoder.encode(`opendesk:limits:v1:${scope}:${value}`),
  );
  return encodeBase64Url(new Uint8Array(signature));
}

export async function relayGuardKeys(context: Context<AppEnvironment>, secret: string) {
  const address = context.get("address");
  const browser = browserId(context);
  const keys = [protectionKey(secret, "network", address)];
  if (browser) keys.push(protectionKey(secret, "browser", browser));
  return Promise.all(keys);
}
