import { expect, type Locator } from "@playwright/test";
import { test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

const ARROW_HOTSPOT = " 0 0, default";
const CIRCLE_HOTSPOT = " 5 5, default";
const CIRCLE_AT_QUARTER_ACROSS_THREE_QUARTERS_DOWN = { x: 235, y: 400, width: 10, height: 10 };

const ownCursor = (surface: Locator) => surface.evaluate((element) => element.style.cursor);

async function roundedBox(overlay: Locator) {
  const box = await overlay.boundingBox();
  if (!box) return null;
  return {
    x: Math.round(box.x),
    y: Math.round(box.y),
    width: Math.round(box.width),
    height: Math.round(box.height),
  };
}

test("the browser draws the remote cursor, as its own or where the host reports it", async ({
  lab,
}) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  await connectAndWatch(viewer, machine);
  const { page } = viewer;
  const surface = page.locator("#surface");
  const overlay = surface.locator("canvas");

  await page.mouse.move(240, 405);
  await expect.poll(() => ownCursor(surface)).toContain(ARROW_HOTSPOT);
  expect(await ownCursor(surface)).toContain("data:image/png;base64,");
  await expect(overlay).toBeHidden();

  await page.mouse.down();
  await page.mouse.up();
  await expect.poll(() => ownCursor(surface)).toContain(CIRCLE_HOTSPOT);

  await page.evaluate(() => window.didideskViewer.close());
  await connectAndWatch(viewer, machine, ["view"]);
  await page.mouse.move(700, 100);

  await expect(overlay).toBeVisible();
  await expect
    .poll(() => roundedBox(overlay))
    .toEqual(CIRCLE_AT_QUARTER_ACROSS_THREE_QUARTERS_DOWN);
  expect(await ownCursor(surface)).toBe("");
});
