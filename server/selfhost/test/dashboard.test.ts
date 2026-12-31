import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { mkdir, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { Brand } from "../src/branded-page.ts";
import { loadDashboard } from "../src/dashboard.ts";
import { temporaryFolder } from "./support/selfhost-server.ts";

const plain: Brand = { name: "OpenDesk", assets: { logo: null, favicon: null } };
const page = `<!doctype html><head>
<meta name="application-name" content="OpenDesk" />
<title>OpenDesk</title>
<link rel="icon" href="/assets/favicon-1a2b.svg" type="image/svg+xml" />
<link rel="apple-touch-icon" href="/assets/touch-1a2b.png" />
</head>`;

let root: string;
let serve: Awaited<ReturnType<typeof loadDashboard>>;

beforeAll(async () => {
  root = await temporaryFolder();
  await mkdir(join(root, "dist/assets"), { recursive: true });
  await writeFile(join(root, "secret.txt"), "outside");
  await writeFile(join(root, "dist/index.html"), "<!doctype html>index");
  await writeFile(join(root, "dist/assets/app-1a2b.js"), "export {}");
  serve = await loadDashboard(join(root, "dist"), plain);
});
afterAll(() => rm(root, { recursive: true }));

async function get(path: string) {
  const response = await serve(new Request(`http://server.test${path}`));
  return {
    text: await response.text(),
    cache: response.headers.get("cache-control"),
  };
}

describe("dashboard files", () => {
  test("caches hashed assets and revalidates the page", async () => {
    expect(await get("/assets/app-1a2b.js")).toEqual({
      text: "export {}",
      cache: "public, max-age=31536000, immutable",
    });
    expect((await get("/")).cache).toBe("no-cache");
  });

  test("falls back to the page for client routes and missing files", async () => {
    for (const path of ["/machines/abc", "/assets/gone.js", "/%"]) {
      expect(await get(path)).toEqual({ text: "<!doctype html>index", cache: "no-cache" });
    }
  });

  test("never reads outside its folder", async () => {
    for (const path of ["/../secret.txt", "/%2e%2e%2fsecret.txt", "/assets/..%2f..%2fsecret.txt"]) {
      expect((await get(path)).text).toBe("<!doctype html>index");
    }
  });

  test("refuses a folder without a built page", async () => {
    await expect(loadDashboard(join(root, "dist/assets"), plain)).rejects.toThrow("no index.html");
    await expect(loadDashboard(join(root, "missing"), plain)).rejects.toThrow("dashboard");
  });
});

const picture = (type: string) => ({ type, bytes: new Uint8Array(), version: "abc123" });

async function branded(brand: Brand): Promise<string> {
  const folder = join(root, crypto.randomUUID());
  await mkdir(folder);
  await writeFile(join(folder, "index.html"), page);
  const respond = await loadDashboard(folder, brand);
  const response = await respond(new Request("http://server.test/machines"));
  expect(response.headers.get("content-type")).toBe("text/html;charset=utf-8");
  return response.text();
}

describe("the branded page", () => {
  test("keeps the standard page when nothing is customized", async () => {
    const html = await branded(plain);
    expect(html).toContain("<title>OpenDesk</title>");
    expect(html).toContain('href="/assets/favicon-1a2b.svg"');
    expect(html).toContain('href="/assets/touch-1a2b.png"');
  });

  test("escapes the name", async () => {
    const html = await branded({ ...plain, name: '</title><script>"Acme" & Co' });
    expect(html).toContain('<title>&lt;/title&gt;&lt;script&gt;"Acme" &amp; Co</title>');
    expect(html).toContain('content="</title><script>&quot;Acme&quot; & Co"');
    expect(html).not.toContain("OpenDesk");
  });

  test("points at the favicon and uses only a PNG as the touch icon", async () => {
    const favicon = "/branding/favicon?v=abc123";
    const svg = await branded({
      ...plain,
      assets: { logo: null, favicon: picture("image/svg+xml") },
    });
    expect(svg).toContain(`<link rel="icon" href="${favicon}" type="image/svg+xml"`);
    expect(svg).not.toContain("apple-touch-icon");
    const png = await branded({ ...plain, assets: { logo: null, favicon: picture("image/png") } });
    expect(png).toContain(`<link rel="icon" href="${favicon}" type="image/png"`);
    expect(png).toContain(`<link rel="apple-touch-icon" href="${favicon}"`);
  });
});
