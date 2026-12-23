import { expect, test } from "bun:test";
import { cutOffUser } from "../src/machines/cut-off.ts";
import { createSite, machine } from "./support/site.ts";

test("reports a cut-off that did not reach Dididesk, so that it can be retried", async () => {
  const unavailable = Bun.serve({ port: 0, fetch: () => new Response(null, { status: 503 }) });
  const site = await createSite(unavailable.url.origin);
  site.machines.save("ada", machine("studio"));

  await expect(cutOffUser(site.config, site.machines, "ada")).rejects.toThrow("status 503");

  expect(site.machines.list("ada")).toHaveLength(1);
  await unavailable.stop(true);
});
