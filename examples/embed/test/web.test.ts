import { describe, expect, test } from "bun:test";
import { buildWebAssets } from "../src/web-assets.ts";
import { APP_ORIGIN, createSite } from "./support/site.ts";

describe("the page", () => {
  test("is served with its script, styles and a policy that names Dididesk", async () => {
    const site = await createSite("https://desk.example.com", await buildWebAssets());
    const visitor = site.visitor();

    const [page, script, styles] = await Promise.all(
      ["/", "/app.js", "/styles.css"].map((path) => visitor.request("GET", path, undefined, null)),
    );

    expect([page?.status, script?.status, styles?.status]).toEqual([200, 200, 200]);
    const policy = page?.headers.get("content-security-policy");
    expect(policy).toContain("default-src 'none'");
    expect(policy).toContain("script-src 'self';");
    expect(policy).toContain("connect-src 'self' wss://desk.example.com;");
    expect(await page?.text()).toContain(`<script type="module" src="/app.js">`);
    expect(await script?.text()).not.toContain("process.env");
    expect(new URL(APP_ORIGIN).protocol).toBe("http:");
  });
});
