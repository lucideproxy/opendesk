import { describe, expect, test } from "bun:test";
import { readSettings } from "../src/settings.ts";

const base = {
  PUBLIC_ORIGIN: "https://desk.example",
  AUTH_SECRET: "settings-test-secret-0123456789abcdef",
};
const cloudflare = { TURN_KEY_ID: "key", TURN_KEY_API_TOKEN: "token" };
const coturn = { COTURN_URLS: "turn:turn.desk.example:3478", COTURN_SECRET: "shared" };

function routesFor(environment: Record<string, string>): string[] {
  return readSettings({ ...base, ...environment }).configuration.routes;
}

describe("routes", () => {
  test("keeps the order and the choice that OPENDESK_ROUTES gives", () => {
    const everything = { ...cloudflare, ...coturn };
    for (const routes of [
      ["direct", "coturn", "cloudflare"],
      ["coturn"],
      ["cloudflare", "direct"],
      ["direct"],
    ]) {
      expect(routesFor({ ...everything, OPENDESK_ROUTES: routes.join(", ") })).toEqual(routes);
    }
  });

  test("uses every configured route when none are listed", () => {
    expect(routesFor({})).toEqual(["direct"]);
    expect(routesFor(coturn)).toEqual(["direct", "coturn"]);
    expect(routesFor({ ...cloudflare, ...coturn })).toEqual(["direct", "cloudflare", "coturn"]);
  });

  test("refuses a listed route that is missing a setting", () => {
    const refusals: [Record<string, string>, string][] = [
      [{ OPENDESK_ROUTES: "cloudflare,direct" }, "TURN_KEY_ID and TURN_KEY_API_TOKEN is not set"],
      [{ OPENDESK_ROUTES: "cloudflare", TURN_KEY_ID: "key" }, "TURN_KEY_API_TOKEN is not set"],
      [{ OPENDESK_ROUTES: "coturn", COTURN_SECRET: "shared" }, "COTURN_URLS is not set"],
      [{ OPENDESK_ROUTES: "coturn", COTURN_URLS: coturn.COTURN_URLS }, "COTURN_SECRET is not set"],
    ];
    for (const [environment, message] of refusals) {
      expect(() => routesFor(environment)).toThrow(message);
    }
  });

  test("refuses unknown and empty route lists", () => {
    expect(() => routesFor({ OPENDESK_ROUTES: "direct,relay" })).toThrow('"relay" is not one of');
    expect(() => routesFor({ OPENDESK_ROUTES: " , " })).toThrow("lists no route");
  });
});

describe("other settings", () => {
  test("takes daily or monthly relay limits from the example file's blank settings", () => {
    const blank = {
      ...base,
      RELAY_MINUTES_PER_DAY: "",
      RELAY_TOTAL_MINUTES_PER_DAY: "",
      RELAY_MINUTES_PER_MONTH: "",
      RELAY_TOTAL_MINUTES_PER_MONTH: "",
    };
    const budget = (changes: Record<string, string>) =>
      readSettings({ ...blank, ...changes }).configuration.relayBudget;
    expect(budget({})).toBeNull();
    expect(budget({ RELAY_MINUTES_PER_DAY: "30" })?.period).toBe("day");
    expect(budget({ RELAY_MINUTES_PER_MONTH: "30" })?.period).toBe("month");
  });

  test("names what is missing", () => {
    expect(() => readSettings({})).toThrow("PUBLIC_ORIGIN is missing or invalid");
    expect(() => readSettings({ ...base, AUTH_SECRET: "short" })).toThrow("AUTH_SECRET");
  });

  test("refuses a bad port or proxy", () => {
    expect(() => readSettings({ ...base, PORT: "http" })).toThrow("PORT");
    for (const proxy of ["caddy", "10.0.0.0/33", "10.0.0.0/", "10.0.0.0/8/8"]) {
      expect(() => readSettings({ ...base, OPENDESK_TRUSTED_PROXIES: proxy })).toThrow(
        "OPENDESK_TRUSTED_PROXIES",
      );
    }
  });

  test("trusts no proxy unless one is configured", () => {
    expect(readSettings(base).trustedProxies).toEqual([]);
  });
});
