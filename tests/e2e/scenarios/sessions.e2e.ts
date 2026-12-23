import { expect, type Page } from "@playwright/test";
import { encodePointer } from "@dididesk/protocol";
import { expectMovingPicture, expectStatus } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

test("the same account takes over its own session", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  await connectAndWatch(viewer, machine);
  const second = await lab.anotherTab(viewer, server);

  await connectAndWatch(second, machine);

  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "replaced" });
  await expectMovingPicture(second.page);
});

async function sendRawInput(page: Page): Promise<void> {
  const packet = encodePointer({ kind: "absolute", sequence: 1_000, x: 100, y: 100 });
  const messages = [
    { type: "key", code: "KeyA", down: true },
    { type: "button", button: 0, down: true, x: 100, y: 100 },
    { type: "wheel", dx: 0, dy: 120 },
  ];
  for (const message of messages) {
    const sent = await page.evaluate(
      (text) => window.didideskRtc.send("control", text),
      JSON.stringify(message),
    );
    expect(sent).toBe(true);
  }
  expect(
    await page.evaluate((bytes) => window.didideskRtc.send("pointer", bytes), [...packet]),
  ).toBe(true);
}

async function useMouseAndKeyboard(page: Page): Promise<void> {
  await page.mouse.click(200, 150);
  await page.locator("#surface").focus();
  await page.keyboard.press("KeyA");
  await page.mouse.wheel(0, 120);
}

test("view only access cannot send input", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { host, viewer, machine } = await pairedSession(lab, server);
  await connectAndWatch(viewer, machine, ["view"]);
  expect(await expectStatus(viewer.page, "connected")).toMatchObject({ canControl: false });

  await useMouseAndKeyboard(viewer.page);
  await sendRawInput(viewer.page);
  await viewer.page.waitForTimeout(500);
  expect(await host.events()).toEqual([]);

  await viewer.page.evaluate(() => window.didideskViewer.close());
  const controller = await lab.anotherTab(viewer, server);
  await connectAndWatch(controller, machine);
  await useMouseAndKeyboard(controller.page);
  await expect.poll(async () => (await host.events()).length).toBeGreaterThan(0);
});
