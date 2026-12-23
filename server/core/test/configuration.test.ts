import { describe, expect, test } from "bun:test";
import { readConfiguration } from "../src/configuration.ts";
import { createIceProviders } from "../src/ice/providers.ts";
import { systemClock } from "../src/support/clock.ts";

const required = {
  PUBLIC_ORIGIN: "https://desk.example/",
  AUTH_SECRET: "0123456789abcdef0123456789abcdef",
};
const cloudflare = { TURN_KEY_ID: "id", TURN_KEY_API_TOKEN: "token" };
const coturn = { COTURN_URLS: "turn:a.example, turns:b.example", COTURN_SECRET: "secret" };

function urlsOf(scheme: string, length: number) {
  return Array.from({ length }, (_, index) => `${scheme}:relay${index}.example:3478`).join(",");
}

function routesFor(environment: Record<string, string>) {
  return readConfiguration({ ...required, ...environment }).routes;
}

describe("configuration", () => {
  test("only needs an origin and a secret", () => {
    expect(readConfiguration(required)).toEqual({
      name: "OpenDesk",
      publicOrigin: "https://desk.example",
      authSecret: required.AUTH_SECRET,
      signup: "first",
      routes: ["direct"],
      routeTimeoutMs: 4000,
      cloudflare: null,
      coturn: null,
      stunUrls: ["stun:stun.cloudflare.com:3478"],
      relayTtlSeconds: 86_400,
      relayMinutesPerMonth: null,
    });
  });

  test("keeps the listed route order and drops routes without settings", () => {
    expect(routesFor({ ...cloudflare, ...coturn })).toEqual(["direct", "cloudflare", "coturn"]);
    expect(routesFor({ ...coturn, ROUTES: "cloudflare,coturn,direct" })).toEqual([
      "coturn",
      "direct",
    ]);
    expect(routesFor({ ...cloudflare, TURN_KEY_ID: "", TURN_KEY_API_TOKEN: "" })).toEqual([
      "direct",
    ]);
  });

  test("creates a provider for every configured route", () => {
    const configuration = readConfiguration({ ...required, ...cloudflare, ...coturn });
    const providers = createIceProviders(configuration, systemClock);
    expect(Object.keys(providers)).toEqual(["cloudflare", "coturn", "direct"]);
  });

  test("takes at most eight STUN and eight TURN addresses", () => {
    const full = {
      STUN_URLS: urlsOf("stun", 8),
      COTURN_URLS: urlsOf("turn", 8),
      COTURN_SECRET: "s",
    };
    const configuration = readConfiguration({ ...required, ...full });
    expect(configuration.stunUrls).toHaveLength(8);
    expect(configuration.coturn?.urls).toHaveLength(8);
    for (const [setting, scheme] of [
      ["STUN_URLS", "stun"],
      ["COTURN_URLS", "turn"],
    ] as const) {
      const read = () => readConfiguration({ ...required, ...full, [setting]: urlsOf(scheme, 9) });
      expect(read).toThrow(`${setting} takes between 1 and 8 comma-separated URLs`);
    }
  });

  test("takes only a bare web origin and says what it expects", () => {
    const origins = [
      "https://desk.example/app",
      "https://https://desk.example",
      "https://someone:hunter2@desk.example",
      "https://desk.example?tab=1",
      "https://desk.example#top",
      "ftp://desk.example",
    ];
    for (const origin of origins) {
      const read = () => readConfiguration({ ...required, PUBLIC_ORIGIN: origin });
      expect(read).toThrow("PUBLIC_ORIGIN must be only a scheme and host");
      expect(read).not.toThrow(origin);
    }
    const local = readConfiguration({ ...required, PUBLIC_ORIGIN: "HTTP://LocalHost:8787" });
    expect(local.publicOrigin).toBe("http://localhost:8787");
  });

  test("names the setting that is wrong without repeating its value", () => {
    const failures: [Record<string, string>, string][] = [
      [{ AUTH_SECRET: "too-short" }, "AUTH_SECRET"],
      [{ PUBLIC_ORIGIN: "desk" }, "PUBLIC_ORIGIN"],
      [{ SIGNUP: "true" }, "SIGNUP"],
      [{ ROUTES: "carrier-pigeon" }, "ROUTES"],
      [{ ROUTES: "coturn" }, "ROUTES"],
      [{ RELAY_TTL_SECONDS: "172801" }, "RELAY_TTL_SECONDS"],
      [{ TURN_KEY_ID: "id" }, "TURN_KEY_API_TOKEN"],
      [{ COTURN_SECRET: "secret" }, "COTURN_URLS"],
    ];
    for (const [change, setting] of failures) {
      expect(() => readConfiguration({ ...required, ...change })).toThrow(setting);
    }
    expect(() => readConfiguration({ ...required, AUTH_SECRET: "too-short" })).not.toThrow(
      "too-short",
    );
  });
});
