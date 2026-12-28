import { env } from "cloudflare:workers";
import { expect, test } from "vitest";
import worker from "../../src/index.ts";
import { incoming } from "./registry.ts";

async function get(path: string) {
  const response = await worker.fetch(incoming(`https://opendesk.example${path}`), env);
  await response.text();
  const { headers } = response;
  return { type: headers.get("content-type"), cache: headers.get("cache-control") };
}

test("hashed assets are cached for good and pages are not", async () => {
  expect(await get("/assets/app-1a2b.js")).toEqual({
    type: expect.stringContaining("javascript") as string,
    cache: "public, max-age=31536000, immutable",
  });
  for (const path of ["/", "/machines", "/assets/gone.js"]) {
    const { type, cache } = await get(path);
    expect(type, path).toContain("text/html");
    expect(cache, path).not.toContain("immutable");
  }
});
