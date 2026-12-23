import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { $ } from "bun";
import { type Bitmap, renderBitmaps } from "./render.ts";
import { deskPictures } from "./scene.ts";

const ICON_POINT_SIZES = [16, 32, 128, 256, 512];
const RETINA_DPI = 144;
const TILE_INSIDE_APP_ICON = "100 100 824 824";

const inBrand = (name: string) => join(import.meta.dir, name);

const { awake, asleep } = deskPictures();
await Bun.write(inBrand("desk.png"), awake);
await Bun.write(inBrand("deskAsleep.png"), asleep);

const work = await mkdtemp(join(tmpdir(), "dididesk-icon-"));
const iconset = join(work, "Dididesk.iconset");

function iconAt(points: number, scale: 1 | 2): Bitmap {
  const pixels = points * scale;
  const suffix = scale === 2 ? "@2x" : "";
  return {
    source: pixels === 16 ? "app-icon-16.svg" : "app-icon.svg",
    output: join(iconset, `icon_${points}x${points}${suffix}.png`),
    width: pixels,
    height: pixels,
  };
}

function trayAt(source: string, name: string, width: number, scale: 1 | 2): Bitmap {
  const suffix = scale === 2 ? "@2x" : "";
  return {
    source,
    output: inBrand(`${name}${suffix}.png`),
    width: width * scale,
    height: 16 * scale,
  };
}

const retinaTrays = [
  trayAt("tray.svg", "trayTemplate", 16, 2),
  trayAt("tray-connected.svg", "trayConnectedTemplate", 24, 2),
];

try {
  await renderBitmaps([
    ...ICON_POINT_SIZES.flatMap((points) => [iconAt(points, 1), iconAt(points, 2)]),
    trayAt("tray.svg", "trayTemplate", 16, 1),
    trayAt("tray-connected.svg", "trayConnectedTemplate", 24, 1),
    ...retinaTrays,
    {
      source: "app-icon.svg",
      output: inBrand("apple-touch-icon.png"),
      width: 180,
      height: 180,
      viewBox: TILE_INSIDE_APP_ICON,
      unclipped: true,
    },
    { source: "social.svg", output: inBrand("social.png"), width: 1200, height: 630 },
  ]);
  for (const { output } of retinaTrays)
    await $`sips -s dpiWidth ${RETINA_DPI} -s dpiHeight ${RETINA_DPI} ${output}`.quiet();
  await $`iconutil --convert icns --output ${inBrand("Dididesk.icns")} ${iconset}`;
} finally {
  await rm(work, { recursive: true, force: true });
}
