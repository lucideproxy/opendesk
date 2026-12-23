import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { encodeTimingBits } from "@dididesk/protocol";
import { artifacts } from "../lib/build.ts";
import { describeReport } from "../probe/report.ts";

const DELAY_MS = 120;

test("the in-page probe measures a known delay in real video frames", async ({ page }) => {
  await page.addInitScript({ path: join(artifacts().pageScripts, "probe.js") });
  await page.goto("about:blank");
  await page.evaluate(
    ({ delay, patterns }) => {
      const canvas = document.createElement("canvas");
      canvas.width = 1920;
      canvas.height = 1080;
      const context = canvas.getContext("2d");
      if (!context) throw new Error("no canvas");
      const video = document.createElement("video");
      video.muted = true;
      video.autoplay = true;
      video.srcObject = canvas.captureStream();
      document.body.append(video);
      let frame = 0;
      const paint = () => {
        const bytes = new Uint8Array(9);
        const view = new DataView(bytes.buffer);
        frame += 1;
        view.setUint32(0, frame, true);
        view.setUint32(4, (Date.now() - delay) >>> 0, true);
        bytes[8] = bytes.subarray(0, 8).reduce((sum, byte) => sum ^ byte, 0);
        context.fillStyle = "#506070";
        context.fillRect(0, 0, 1920, 1080);
        for (let bit = 0; bit < patterns; bit += 1) {
          context.fillStyle = ((bytes[bit >> 3] ?? 0) >> (bit & 7)) & 1 ? "#fff" : "#000";
          context.fillRect(bit * 24, 0, 24, 24);
        }
        requestAnimationFrame(paint);
      };
      paint();
    },
    { delay: DELAY_MS, patterns: encodeTimingBits({ frame: 0, capturedAt: 0 }).length },
  );
  await page.waitForFunction(() => window.didideskProbe.last() !== null);
  await page.evaluate(() => window.didideskProbe.restart());
  await page.waitForTimeout(2000);
  const report = await page.evaluate(() => window.didideskProbe.report());
  console.log(describeReport(report));

  expect(report.invalid).toBe(0);
  expect(report.frames).toBeGreaterThan(60);
  expect(report.latency.median).toBeGreaterThanOrEqual(DELAY_MS - 2);
  expect(report.latency.median).toBeLessThan(DELAY_MS + 60);
  expect(report.cost.median).toBeLessThan(8);
});
