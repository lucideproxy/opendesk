import { expect, type Page } from "@playwright/test";
import { expectMovingPicture, viewerLog } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

const LEFT_HZ = 440;
const RIGHT_HZ = 660;
const AUDIBLE_DB = -40;
const SEPARATION_DB = 15;

const packets = (page: Page) => page.evaluate(() => window.opendeskRtc.soundPackets());
const sound = (page: Page) => page.evaluate(() => window.opendeskViewer.sound());
const setMuted = (page: Page, muted: boolean) =>
  page.evaluate((value) => window.opendeskViewer.setMuted(value), muted);

async function expectStereoTone(page: Page): Promise<void> {
  await expect
    .poll(async () => {
      const { left, right } = await page.evaluate(
        (hertz) => window.opendeskRtc.loudness(hertz),
        [LEFT_HZ, RIGHT_HZ],
      );
      const [low = -200, highLeak = 0] = left;
      const [lowLeak = 0, high = -200] = right;
      return {
        audible: Math.min(low, high) > AUDIBLE_DB,
        stereo: Math.min(low - highLeak, high - lowLeak) > SEPARATION_DB,
      };
    })
    .toEqual({ audible: true, stereo: true });
}

async function expectNoMorePackets(page: Page): Promise<void> {
  await page.waitForTimeout(300);
  const before = await packets(page);
  await page.waitForTimeout(700);
  expect(await packets(page)).toBe(before);
}

test("the sound of the computer is heard in stereo, only while it is on", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server, { sound: "tone" });
  const { page } = viewer;
  await connectAndWatch(viewer, machine, ["view"]);

  expect(await sound(page)).toEqual({ available: true, muted: true });
  await expectNoMorePackets(page);
  expect(await packets(page)).toBe(0);

  await setMuted(page, false);
  await expectStereoTone(page);
  await expectMovingPicture(page);

  await setMuted(page, true);
  await expectNoMorePackets(page);

  await setMuted(page, false);
  await expectStereoTone(page);
  expect((await viewerLog(page)).errors).toEqual([]);
});

test("a computer that shares no sound offers none", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  await connectAndWatch(viewer, machine);
  await setMuted(viewer.page, false);

  expect(await sound(viewer.page)).toEqual({ available: false, muted: false });
  expect(await packets(viewer.page)).toBe(0);
  await expectMovingPicture(viewer.page);
});
