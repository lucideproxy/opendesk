import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { $ } from "bun";
import { packIcon } from "./ico.ts";
import { type Bitmap, renderBitmaps } from "./render.ts";
import { deskPictures } from "./scene.ts";

const ICON_POINT_SIZES = [16, 32, 128, 256, 512];
const RETINA_DPI = 144;
const WINDOWS_ICON_SIZES = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256];
const LARGEST_FLAT_ICON = 24;
const TILE_INSIDE_APP_ICON = "100 100 824 824";

const inBrand = (name: string) => join(import.meta.dir, name);

const { awake, asleep } = deskPictures();
await Bun.write(inBrand("desk.png"), awake);
await Bun.write(inBrand("deskAsleep.png"), asleep);

const work = await mkdtemp(join(tmpdir(), "opendesk-icon-"));
const iconset = join(work, "OpenDesk.iconset");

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

function windowsIconAt(size: number): Bitmap {
  return {
    source: size <= LARGEST_FLAT_ICON ? "app-icon-16.svg" : "app-icon-windows.svg",
    output: join(work, `windows-${size}.png`),
    width: size,
    height: size,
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

const windowsIcons = WINDOWS_ICON_SIZES.map(windowsIconAt);

try {
  await renderBitmaps([
    ...windowsIcons,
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
  const images = windowsIcons.map(async ({ width, output }) => ({
    size: width,
    png: await Bun.file(output).bytes(),
  }));
  await Bun.write(inBrand("OpenDesk.ico"), packIcon(await Promise.all(images)));
  await $`iconutil --convert icns --output ${inBrand("OpenDesk.icns")} ${iconset}`;
} finally {
  await rm(work, { recursive: true, force: true });
}
