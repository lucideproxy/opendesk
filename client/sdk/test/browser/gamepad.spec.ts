import type { Page } from "@playwright/test";
import type { GamepadMode } from "../../src/index.ts";
import type { Controls } from "../fake-gamepad.ts";
import { inputOnly } from "../input-messages.ts";
import { expect, test } from "./harness.ts";

function choose(page: Page, mode: GamepadMode | null): Promise<void> {
  return page.evaluate((chosen) => window.harness.setGamepad(chosen), mode);
}

function hold(page: Page, controls: Controls | null): Promise<void> {
  return page.evaluate((held) => window.harness.holdController(held), controls);
}

test("forwards a controller to the host's virtual one and lets go of it", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await hold(page, { down: [0], triggers: [0, 1], axes: [1, 0, 0, -1] });
  await page.waitForTimeout(200);
  expect((await desk.read()).gamepads).toEqual([]);

  await choose(page, "xbox");
  await expect
    .poll(async () => (await desk.read()).gamepads.at(-1))
    .toMatchObject({
      buttons: 1,
      leftTrigger: 0,
      rightTrigger: 255,
      leftX: 32_767,
      leftY: 0,
      rightX: 0,
      rightY: -32_767,
    });
  expect((await desk.read()).gamepadReports.at(-1)).toEqual({
    mode: "xbox",
    controller: "connected",
    host: "ready",
  });

  await page.evaluate(() => window.dispatchEvent(new Event("blur")));
  await expect
    .poll(async () =>
      (await desk.read()).gamepads.some(({ buttons, sequence }) => buttons === 0 && sequence > 1),
    )
    .toBe(true);

  await choose(page, null);
  await expect
    .poll(async () => inputOnly((await desk.read()).control).at(-1))
    .toMatchObject({ type: "gamepad", layout: "off" });
  const { gamepads } = await desk.read();
  await page.waitForTimeout(200);
  expect((await desk.read()).gamepads).toHaveLength(gamepads.length);
});

test("presses keys and moves the mouse without a virtual controller", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await choose(page, "keyboard");
  await hold(page, { down: [0], axes: [0, -1, 1, 0] });
  await expect.poll(async () => (await desk.read()).packets.at(-1)?.kind).toBe("relative");
  await hold(page, null);
  await expect
    .poll(async () => inputOnly((await desk.read()).control))
    .toEqual([
      { type: "key", code: "Enter", down: true },
      { type: "key", code: "KeyW", down: true },
      { type: "key", code: "Enter", down: false },
      { type: "key", code: "KeyW", down: false },
    ]);
  expect((await desk.read()).gamepads).toEqual([]);
});

test("forwards no controller with a view-only grant", async ({ desk }) => {
  const { page } = desk;
  await desk.start("/", ["view"]);
  await desk.plays();
  await hold(page, { down: [0], axes: [1, 0, 0, 0] });
  await choose(page, "xbox");
  await page.waitForTimeout(300);
  await choose(page, "keyboard");
  await page.waitForTimeout(300);
  const { control, packets, gamepads } = await desk.read();
  expect(inputOnly(control)).toEqual([]);
  expect(packets).toEqual([]);
  expect(gamepads).toEqual([]);
});
