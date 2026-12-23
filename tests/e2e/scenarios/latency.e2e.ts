import { expect, type Page } from "@playwright/test";
import { attributeLosses, describeLosses } from "../probe/losses.ts";
import { describeReport, spread } from "../probe/report.ts";
import { test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

const P95_LIMIT_MS = 50;
const WARM_UP_MS = 3000;
const MEASURE_MS = 20_000;
const PAINTED_FPS_FLOOR = 55;
const CURSOR_MOVES = 40;

async function cursorEcho(page: Page) {
  const times: number[] = [];
  for (let move = 1; move <= CURSOR_MOVES; move += 1) {
    await page.evaluate(() => window.didideskRtc.armEcho("#video"));
    await page.mouse.move(100 + move * 15, 100 + move * 7);
    times.push(await page.evaluate(() => window.didideskRtc.echo()));
  }
  return spread(times);
}

test("capture to display latency at 1080p60 stays under 50 ms at p95", async ({
  lab,
}, testInfo) => {
  test.setTimeout(90_000);
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  await connectAndWatch(viewer, machine);

  await viewer.page.waitForTimeout(WARM_UP_MS);
  const before = await viewer.page.evaluate(() => {
    window.didideskProbe.restart();
    return window.didideskRtc.reception();
  });
  await viewer.page.waitForTimeout(MEASURE_MS);
  const [report, after] = await viewer.page.evaluate(async () => {
    const measured = window.didideskProbe.report();
    return [measured, await window.didideskRtc.reception()] as const;
  });
  const losses = attributeLosses(report, before, after);

  const cursor = await cursorEcho(viewer.page);

  console.log(describeReport(report));
  console.log(describeLosses(losses));
  console.log(
    `cursor     mouse move to the position back from the host, median ${cursor.median.toFixed(1)} ms, p95 ${cursor.p95.toFixed(1)} ms over ${CURSOR_MOVES} moves`,
  );
  await testInfo.attach("latency.json", {
    body: JSON.stringify({ ...report, losses, cursorEcho: cursor }, null, 2),
    contentType: "application/json",
  });
  expect(report).toMatchObject({ width: 1920, height: 1080 });
  expect.soft(report.paintedFps, describeLosses(losses)).toBeGreaterThanOrEqual(PAINTED_FPS_FLOOR);
  expect(report.latency.p95).toBeLessThan(P95_LIMIT_MS);
});
