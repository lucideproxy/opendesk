import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { dither } from "../art/dither.ts";
import { PALETTE } from "../art/palette.ts";
import { encodePng } from "../art/png.ts";
import { field } from "../art/scenes/field.ts";
import { HEADLINE } from "../src/headline.ts";

const CHROME =
  process.env.CHROME_PATH ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const OUTPUT = resolve(import.meta.dirname, "../public/og.png");
const FONTS = resolve(dirname(fileURLToPath(import.meta.resolve("@opendesk/ui"))), "fonts");
const MARK = resolve(import.meta.dirname, "../../../brand/mark.svg");

const scene = field({
  width: 400,
  height: 210,
  doorHeight: 92,
  doors: [{ at: 0.83, open: true }],
});
const background = encodePng(dither(scene, PALETTE.length), PALETTE).toString("base64");
const mark = (await Bun.file(MARK).text()).replace("<svg", '<svg width="48"');

const html = `<!doctype html>
<meta charset="utf-8">
<style>
  @font-face { font-family: Pixel; src: url("file://${FONTS}/geist-pixel.woff2"); }
  @font-face { font-family: Sans; src: url("file://${FONTS}/geist-sans.woff2"); font-weight: 100 900; }
  body { position: relative; width: 1200px; height: 630px; margin: 0; overflow: hidden; color: #f4f2fb;
    background: #08070c url("data:image/png;base64,${background}") 0 0 / 1200px 630px; image-rendering: pixelated; }
  div { position: absolute; top: 52px; left: 60px; display: flex; align-items: center; gap: 16px; font: 500 30px Sans; letter-spacing: -0.015em; }
  svg { color: #7c5cff; }
  h1 { position: absolute; top: 158px; left: 56px; margin: 0; font: 400 102px/0.98 Pixel; letter-spacing: -0.03em; }
  p { position: absolute; bottom: 52px; left: 60px; margin: 0; font: 500 32px Sans; letter-spacing: -0.015em; }
</style>
<div>${mark}OpenDesk</div>
<h1>${HEADLINE.join("<br>")}</h1>
<p>Open-source remote desktop</p>`;

const workspace = await mkdtemp(join(tmpdir(), "opendesk-og-"));
try {
  const page = join(workspace, "og.html");
  await Bun.write(page, html);
  const chrome = Bun.spawn(
    [
      CHROME,
      "--headless",
      "--hide-scrollbars",
      "--allow-file-access-from-files",
      "--force-device-scale-factor=1",
      "--window-size=1200,630",
      `--user-data-dir=${join(workspace, "profile")}`,
      `--screenshot=${OUTPUT}`,
      `file://${page}`,
    ],
    { stderr: "pipe" },
  );
  if ((await chrome.exited) !== 0) throw new Error(await new Response(chrome.stderr).text());
} finally {
  await rm(workspace, { recursive: true, force: true });
}
