import { describe, expect, test } from "bun:test";
import { readSiteConfig } from "../site.config.ts";

function withDashboard(url: string) {
  return readSiteConfig({ DIDIDESK_SITE_DOMAIN: "desk.dev", DIDIDESK_DASHBOARD_URL: url }, true);
}

describe("readSiteConfig", () => {
  test("refuses a production build without a domain and names the variable", () => {
    expect(() => readSiteConfig({}, true)).toThrow("DIDIDESK_SITE_DOMAIN is not set");
    expect(() => readSiteConfig({ DIDIDESK_SITE_DOMAIN: "" }, true)).toThrow("is not set");
  });

  test("falls back to a reserved domain during development", () => {
    expect(readSiteConfig({}, false).origin).toBe("https://opendesk.example");
  });

  test.each(["https://desk.dev", "desk.dev/", "Desk.dev", "localhost", "desk..dev", "a b.dev"])(
    "refuses %p as a domain",
    (domain) => {
      expect(() => readSiteConfig({ DIDIDESK_SITE_DOMAIN: domain }, true)).toThrow("bare domain");
    },
  );

  test("derives every address from the domain", () => {
    expect(readSiteConfig({ DIDIDESK_SITE_DOMAIN: "desk.dev" }, true)).toEqual({
      name: "Dididesk",
      domain: "desk.dev",
      origin: "https://desk.dev",
      githubUrl: "https://github.com/lucideproxy/opendesk",
      dashboardUrl: "https://desk.dev/machines",
    });
  });

  test("takes a separate dashboard address, but only over https", () => {
    expect(withDashboard("https://my.desk.dev/").dashboardUrl).toBe("https://my.desk.dev/");
    expect(() => withDashboard("http://my.desk.dev")).toThrow("https URL");
    expect(() => withDashboard("my.desk.dev")).toThrow("https URL");
  });
});
