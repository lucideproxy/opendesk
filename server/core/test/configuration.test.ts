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
      branding: { accent: null, helpUrl: null, downloads: { mac: null, windows: null } },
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
      relayTotalMinutesPerMonth: null,
      securityEvents: "off",
    });
  });

  test("a shared budget requires a smaller personal limit and caps the initial reservation", () => {
    const shared = { ...required, RELAY_TOTAL_MINUTES_PER_MONTH: "100" };
    expect(() => readConfiguration(shared)).toThrow("RELAY_MINUTES_PER_MONTH");
    expect(() => readConfiguration({ ...shared, RELAY_MINUTES_PER_MONTH: "100" })).toThrow(
      "RELAY_MINUTES_PER_MONTH",
    );
    const settings = { ...shared, RELAY_MINUTES_PER_MONTH: "20" };
    expect(readConfiguration(settings).relayTtlSeconds).toBe(600);
    expect(readConfiguration({ ...shared, RELAY_MINUTES_PER_MONTH: "5" }).relayTtlSeconds).toBe(
      300,
    );
    expect(() => readConfiguration({ ...settings, RELAY_TTL_SECONDS: "601" })).toThrow(
      "RELAY_TTL_SECONDS",
    );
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

  test("reads branding and resolves paths against its own origin", () => {
    const { branding } = readConfiguration({
      ...required,
      ACCENT_COLOR: "#2F6bff",
      HELP_URL: "mailto:help@desk.example",
      MAC_DOWNLOAD_URL: "/files/OpenDesk.zip",
      WINDOWS_DOWNLOAD_URL: "https://files.example/setup.exe?v=2",
    });
    expect(branding).toEqual({
      accent: "#2F6bff",
      helpUrl: "mailto:help@desk.example",
      downloads: {
        mac: "https://desk.example/files/OpenDesk.zip",
        windows: "https://files.example/setup.exe?v=2",
      },
    });
  });

  test("refuses unsafe links in every branding setting", () => {
    const unsafe = [
      "javascript:alert(1)",
      "data:text/html,hi",
      "http://files.example/app",
      "//files.example/app",
      "/\\files.example/app",
      "/\t/files.example/app",
      "https:files.example/app",
      "https://ada:hunter2@files.example/app",
      "files/app",
      "https://",
    ];
    for (const setting of ["HELP_URL", "MAC_DOWNLOAD_URL", "WINDOWS_DOWNLOAD_URL"]) {
      for (const link of unsafe) {
        const read = () => readConfiguration({ ...required, [setting]: link });
        expect(read, `${setting}=${link}`).toThrow(`${setting} must be an https:// address`);
        expect(read).not.toThrow("hunter2");
      }
    }
    for (const link of ["mailto:", "mailto:help@desk.example?bcc=all@desk.example"]) {
      expect(() => readConfiguration({ ...required, HELP_URL: link })).toThrow("HELP_URL");
    }
    const mailed = { ...required, MAC_DOWNLOAD_URL: "mailto:help@desk.example" };
    expect(() => readConfiguration(mailed)).toThrow("MAC_DOWNLOAD_URL");
  });

  test("takes only a six digit accent color", () => {
    for (const color of ["2f6bff", "#fff", "#2f6bff80", "red", "#2f6bff;color:red"]) {
      expect(() => readConfiguration({ ...required, ACCENT_COLOR: color })).toThrow(
        "ACCENT_COLOR must be a # and six hex digits",
      );
    }
  });

  test("names the setting that is wrong without repeating its value", () => {
    const failures: [Record<string, string>, string][] = [
      [{ AUTH_SECRET: "too-short" }, "AUTH_SECRET"],
      [{ PUBLIC_ORIGIN: "desk" }, "PUBLIC_ORIGIN"],
      [{ SIGNUP: "true" }, "SIGNUP"],
      [{ ROUTES: "carrier-pigeon" }, "ROUTES"],
      [{ ROUTES: "coturn" }, "ROUTES"],
      [{ RELAY_TTL_SECONDS: "172801" }, "RELAY_TTL_SECONDS"],
      [{ SECURITY_EVENTS: "full" }, "SECURITY_EVENTS must be off, hashed or ip"],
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
