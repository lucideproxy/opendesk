import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

export type Bitmap = {
  source: string;
  output: string;
  width: number;
  height: number;
  viewBox?: string;
  unclipped?: boolean;
};

const CHROME =
  process.env["CHROME_PATH"] ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const FONT_URL = /url\("([^"]+\.woff2)"\)/g;
const TIMEOUT_MS = 60_000;

async function readWithEmbeddedFonts(path: string): Promise<string> {
  const svg = await Bun.file(path).text();
  const urls = new Set([...svg.matchAll(FONT_URL)].map((match) => match[1] ?? ""));
  let embedded = svg;
  for (const url of urls) {
    const font = await Bun.file(join(import.meta.dir, url)).bytes();
    embedded = embedded.replaceAll(url, `data:font/woff2;base64,${font.toBase64()}`);
  }
  return embedded;
}

export async function renderBitmaps(bitmaps: Bitmap[]): Promise<void> {
  const profile = await mkdtemp(join(tmpdir(), "dididesk-brand-"));
  const finished = Promise.withResolvers<true>();
  const sources = new Set(bitmaps.map((bitmap) => bitmap.source));
  const server = Bun.serve({
    port: 0,
    hostname: "127.0.0.1",
    routes: {
      "/": () => new Response(Bun.file(join(import.meta.dir, "render.html"))),
      "/bitmaps": () => Response.json(bitmaps),
      "/source/:name": async ({ params }) =>
        sources.has(params.name)
          ? new Response(await readWithEmbeddedFonts(join(import.meta.dir, params.name)))
          : new Response(null, { status: 404 }),
      "/bitmap/:index": async (request) => {
        const bitmap = bitmaps[Number(request.params.index)];
        if (!bitmap) return new Response(null, { status: 404 });
        await Bun.write(bitmap.output, await request.arrayBuffer());
        return new Response(null, { status: 204 });
      },
      "/finished": () => {
        finished.resolve(true);
        return new Response(null, { status: 204 });
      },
      "/failed": async (request) => {
        finished.reject(new Error(`rendering failed: ${await request.text()}`));
        return new Response(null, { status: 204 });
      },
    },
  });
  const chrome = Bun.spawn(
    [
      CHROME,
      "--headless=new",
      "--use-mock-keychain",
      "--password-store=basic",
      "--no-first-run",
      "--force-color-profile=srgb",
      `--user-data-dir=${profile}`,
      server.url.href,
    ],
    { stdout: "ignore", stderr: "ignore" },
  );
  const timer = setTimeout(
    () => finished.reject(new Error(`Chrome did not finish within ${TIMEOUT_MS} ms`)),
    TIMEOUT_MS,
  );
  try {
    await Promise.race([
      finished.promise,
      chrome.exited.then((code) => {
        throw new Error(`Chrome exited with code ${code} before rendering finished`);
      }),
    ]);
  } finally {
    clearTimeout(timer);
    chrome.kill();
    await chrome.exited;
    await server.stop(true);
    await rm(profile, { recursive: true, force: true, maxRetries: 5 });
  }
}
