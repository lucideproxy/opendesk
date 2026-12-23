import { expect } from "@playwright/test";
import { expectStatus, viewerLog } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

test("pairs, connects and shows a moving picture with a valid timing code", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);

  await connectAndWatch(viewer, machine);
  await viewer.page.evaluate(() => window.didideskProbe.restart());
  await viewer.page.waitForTimeout(2000);
  const report = await viewer.page.evaluate(() => window.didideskProbe.report());

  expect(await expectStatus(viewer.page, "connected")).toMatchObject({
    route: "direct",
    relayed: false,
    canControl: true,
  });
  expect(report).toMatchObject({ width: 1920, height: 1080, invalid: 0 });
  expect(report.frames).toBeGreaterThan(60);
  expect(report.latency.median).toBeGreaterThan(-5);
  expect(report.latency.median).toBeLessThan(500);
  expect((await viewerLog(viewer.page)).errors).toEqual([]);
});
