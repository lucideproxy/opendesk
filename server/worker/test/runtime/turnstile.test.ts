import { env } from "cloudflare:workers";
import { afterEach, beforeAll, expect, test, vi } from "vitest";
import worker from "../../src/index.ts";
import { turnstile } from "../../src/turnstile.ts";
import { turnUsage } from "../../src/turn-usage-provider.ts";
import { incoming, migrateDatabase } from "./registry.ts";

const primary = "https://opendesk.example";
const old = "https://previous.example";
const settings = {
  PUBLIC_ORIGIN: primary,
  TURNSTILE_SITE_KEY: "site-key",
  TURNSTILE_SECRET: "example-secret",
};
const verified = { success: true, action: "login", hostname: "opendesk.example" };
beforeAll(migrateDatabase);
afterEach(() => {
  vi.restoreAllMocks();
});

function open(path: string, origin = primary, token?: string) {
  const auth = path.startsWith("/api/auth/");
  return worker.fetch(
    incoming(
      origin + path,
      auth
        ? {
            method: "POST",
            headers: {
              origin,
              "cf-connecting-ip": "192.0.2.4",
              "content-type": "application/json",
              ...(token && { "x-opendesk-turnstile": token }),
            },
            body: "{}",
          }
        : undefined,
    ),
    { ...env, ...settings, SIGNUP: "open", PREVIOUS_ORIGIN: old },
  );
}

test("only the designated dashboard offers the widget and sign-up", async () => {
  const config = await open("/api/config");
  expect(await config.json()).toMatchObject({ turnstileSiteKey: "site-key", signup: true });
  const legacy = await open("/api/config", old);
  const value = await legacy.json();
  expect(value).toMatchObject({ signInOrigin: primary, signup: false });
  expect(value).not.toHaveProperty("turnstileSiteKey");
  const page = await open("/machines");
  const policy = page.headers.get("content-security-policy");
  expect(policy).toContain("script-src 'self' https://challenges.cloudflare.com");
  expect(policy).toContain("frame-src https://challenges.cloudflare.com");
  await page.text();
  const normal = await worker.fetch(incoming(primary + "/machines"), env);
  expect(normal.headers.get("content-security-policy")).not.toContain("challenges.cloudflare.com");
  await normal.text();
  expect(turnstile({ PUBLIC_ORIGIN: primary })).toBeUndefined();
});

test("both password routes require a token, and the previous origin cannot use one", async () => {
  const send = vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("unexpected request"));
  for (const path of ["/api/auth/sign-in/email", "/api/auth/sign-up/email"]) {
    for (const reply of [await open(path), await open(path, old, "proof")]) {
      expect(reply.status).toBe(403);
      expect(await reply.json()).toMatchObject({ code: "VERIFICATION_REQUIRED" });
    }
  }
  expect(send).not.toHaveBeenCalled();
});

test.each([
  ["sign-in", "login"],
  ["sign-up", "signup"],
])("%s checks the correct action and rejects replay", async (route, action) => {
  const send = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(Response.json({ ...verified, action }))
    .mockResolvedValueOnce(
      Response.json({ success: false, "error-codes": ["timeout-or-duplicate"] }),
    );
  const path = `/api/auth/${route}/email`;
  const first = await open(path, primary, "signed");
  expect(first.status).toBe(400);
  await first.text();
  const replay = await open(path, primary, "signed");
  expect(replay.status).toBe(403);
  expect(await replay.json()).toMatchObject({ code: "VERIFICATION_REQUIRED" });
  expect(send).toHaveBeenCalledTimes(2);
  const call = send.mock.calls[0];
  expect(call?.[0]).toBe("https://challenges.cloudflare.com/turnstile/v0/siteverify");
  if (!call) throw new Error("expected a request");
  const request = new Request(...call);
  expect(request.method).toBe("POST");
  expect(request.redirect).toBe("manual");
  const body = call[1]?.body;
  expect(body instanceof URLSearchParams && body.toString()).toBe(
    "secret=example-secret&response=signed&remoteip=192.0.2.4",
  );
});

test("malformed, cross-site, expired and unverifiable responses fail closed", async () => {
  for (const result of [
    { ...verified, success: "true" },
    { ...verified, action: "signup" },
    { ...verified, hostname: "other.example" },
    { success: false },
    null,
  ]) {
    const verifier = turnstile(settings, () => Promise.resolve(Response.json(result)));
    expect(await verifier?.verify("login", "token", "unknown")).toBe(false);
  }
  const fail = vi.fn(() => Promise.reject(new Error("offline")));
  const verifier = turnstile(settings, fail);
  expect(await verifier?.verify("login", "x".repeat(2049), "unknown")).toBe(false);
  expect(
    await turnstile({ ...settings, TURNSTILE_SECRET: "" }, fail)?.verify(
      "login",
      "proof",
      "unknown",
    ),
  ).toBe(false);
  expect(fail).not.toHaveBeenCalled();
  expect(await verifier?.verify("login", "proof", "unknown")).toBe(false);
});

test("relay totals cache isolates accounts, keys and viewers and expires", async () => {
  const totals = { ingressBytes: 123, egressBytes: 345, from: "start", to: "end" };
  const read = vi.fn(() => Promise.resolve(totals));
  const options = {
    TURN_ANALYTICS_TOKEN: "example",
    TURN_ANALYTICS_ACCOUNT_ID: "account",
    TURN_KEY_ID: "key",
  };
  expect(turnUsage({ TURN_KEY_ID: "key" }, read)).toBeUndefined();
  const get = turnUsage(options, read);
  expect(await get?.("alice", new Date(0))).toEqual(totals);
  await turnUsage(options, read)?.("alice", new Date(299999));
  expect(read).toHaveBeenCalledTimes(1);
  await get?.("bob", new Date(0));
  await get?.("alice", new Date(300000));
  await turnUsage({ ...options, TURN_KEY_ID: "other" }, read)?.("alice", new Date(300000));
  await turnUsage({ ...options, TURN_ANALYTICS_ACCOUNT_ID: "other" }, read)?.(
    "alice",
    new Date(300000),
  );
  expect(read).toHaveBeenCalledTimes(5);
});

const fetchConfig = (cookie = "", enabled = true) =>
  worker.fetch(incoming(primary + "/api/config", { headers: { cookie } }), {
    ...env,
    RELAY_ABUSE_PROTECTION: enabled ? "on" : "off",
  });

test("only protected dashboards issue a short-lived secure relay cookie and keep it across accounts", async () => {
  const first = await fetchConfig();
  expect(await first.json()).toMatchObject({ relayProtection: true });
  const cookie = first.headers.get("set-cookie") ?? "";
  expect(cookie).toMatch(/^__Host-opendesk-relay=[a-zA-Z0-9_-]{43};/);
  for (const flag of ["HttpOnly", "Secure", "SameSite=Strict", "Max-Age=86400", "Path=/"])
    expect(cookie).toContain(flag);
  const second = await fetchConfig(cookie.split(";")[0]);
  await second.text();
  expect(second.headers.get("set-cookie")).toBeNull();
  const normal = await fetchConfig("", false);
  expect(await normal.json()).not.toHaveProperty("relayProtection");
  expect(normal.headers.get("set-cookie")).toBeNull();
});
