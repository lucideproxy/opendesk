import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { mkdtemp, readdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { $ } from "bun";
import { mark } from "./mark.ts";
import { deskPictures } from "./scene.ts";

const inBrand = (name: string) => join(import.meta.dir, name);

async function pngSize(path: string): Promise<[number, number]> {
  const header = new DataView(await Bun.file(path).slice(0, 24).arrayBuffer());
  return [header.getUint32(16), header.getUint32(20)];
}

test.each(["mark.svg", "favicon.svg", "tray.svg", "tray-connected.svg", "social.svg"])(
  "%s draws the exported mark",
  async (name) => {
    expect(await Bun.file(inBrand(name)).text()).toContain(`d="${mark.path}"`);
  },
);

test.each([
  ["trayTemplate.png", 16, 16],
  ["trayTemplate@2x.png", 32, 32],
  ["trayConnectedTemplate.png", 24, 16],
  ["trayConnectedTemplate@2x.png", 48, 32],
  ["apple-touch-icon.png", 180, 180],
  ["social.png", 1200, 630],
  ["desk.png", 140, 48],
  ["deskAsleep.png", 140, 48],
])("%s is %i by %i", async (name, width, height) => {
  expect(await pngSize(inBrand(name))).toEqual([width, height]);
});

test("the window pictures match the scene", async () => {
  const { awake, asleep } = deskPictures();
  expect(await Bun.file(inBrand("desk.png")).bytes()).toEqual(new Uint8Array(awake));
  expect(await Bun.file(inBrand("deskAsleep.png")).bytes()).toEqual(new Uint8Array(asleep));
});

test("OpenDesk.ico holds every size Windows asks for", async () => {
  const icon = await Bun.file(inBrand("OpenDesk.ico")).arrayBuffer();
  const view = new DataView(icon);
  const found = Array.from({ length: view.getUint16(4, true) }, (_, index) => {
    const entry = 6 + 16 * index;
    const start = view.getUint32(entry + 12, true);
    const png = new DataView(icon, start, view.getUint32(entry + 8, true));
    expect(png.getUint32(0)).toBe(0x89504e47);
    expect(view.getUint8(entry)).toBe(png.getUint32(16) % 256);
    return png.getUint32(16);
  });
  expect(found).toEqual([16, 20, 24, 32, 40, 48, 64, 96, 128, 256]);
});

describe.if(process.platform === "darwin")("OpenDesk.icns", () => {
  let work = "";
  beforeAll(async () => {
    work = await mkdtemp(join(tmpdir(), "opendesk-icns-"));
  });
  afterAll(() => rm(work, { recursive: true, force: true }));

  test("holds every size macOS asks for", async () => {
    const iconset = join(work, "OpenDesk.iconset");
    await $`iconutil --convert iconset --output ${iconset} ${inBrand("OpenDesk.icns")}`;
    const names = await readdir(iconset);
    const sizes = await Promise.all(names.map((name) => pngSize(join(iconset, name))));
    const found = Object.fromEntries(names.map((name, index) => [name, sizes[index]?.[0]]));
    expect(found).toEqual({
      "icon_16x16.png": 16,
      "icon_16x16@2x.png": 32,
      "icon_32x32.png": 32,
      "icon_32x32@2x.png": 64,
      "icon_128x128.png": 128,
      "icon_128x128@2x.png": 256,
      "icon_256x256.png": 256,
      "icon_256x256@2x.png": 512,
      "icon_512x512.png": 512,
      "icon_512x512@2x.png": 1024,
    });
  });
});
