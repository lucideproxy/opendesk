import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { loadBrandAssets } from "../src/brand-assets.ts";
import { describeError } from "../src/errors.ts";
import { startSelfhostServer, temporaryFolder } from "./support/selfhost-server.ts";

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const ICO = new Uint8Array([0, 0, 1, 0, 1, 0]);
const svg = (body: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">${body}</svg>`;
const DRAWING = svg(
  '<style>.a{fill:url(#g)}</style><linearGradient id="g"/><path id="p" class="a" d="M0 0h9"/><use xlink:href="#p"/>',
);

let folder: string;
beforeEach(async () => {
  folder = await temporaryFolder();
});
afterEach(() => rm(folder, { recursive: true }));

async function put(files: Record<string, string | Uint8Array>): Promise<void> {
  for (const [name, contents] of Object.entries(files)) {
    await writeFile(join(folder, name), contents);
  }
}

async function refusal(): Promise<string> {
  try {
    await loadBrandAssets(folder);
  } catch (error) {
    return describeError(error);
  }
  throw new Error("the folder was accepted");
}

describe("branding files", () => {
  test("are optional", async () => {
    const nothing = { logo: null, favicon: null };
    expect(await loadBrandAssets(null)).toEqual(nothing);
    await put({ ".gitignore": "*", "notes.txt": "hello" });
    expect(await loadBrandAssets(folder)).toEqual(nothing);
  });

  test("are found by name, and the logo stands in for a missing favicon", async () => {
    await put({ "Logo.SVG": DRAWING });
    const { logo, favicon } = await loadBrandAssets(folder);
    expect(logo?.type).toBe("image/svg+xml");
    expect(favicon).toEqual(logo);
    await put({ "favicon.ico": ICO });
    expect((await loadBrandAssets(folder)).favicon?.type).toBe("image/x-icon");
  });

  test("change their version with their contents", async () => {
    await put({ "logo.png": PNG });
    const before = (await loadBrandAssets(folder)).logo?.version;
    await put({ "logo.png": new Uint8Array([...PNG, 1]) });
    expect((await loadBrandAssets(folder)).logo?.version).not.toBe(before);
  });

  test("are refused with the reason when they are not usable pictures", async () => {
    const refusals: [Record<string, string | Uint8Array>, string][] = [
      [{ "logo.jpg": "x" }, "logo.jpg must end in .svg, .png, .webp"],
      [{ "favicon.webp": "x" }, "favicon.webp must end in .svg, .png, .ico"],
      [{ "logo.png": "<html>" }, "logo.png (the contents don't match the file type)"],
      [{ "logo.svg": "<html>" }, "logo.svg (the contents don't match the file type)"],
      [{ "logo.svg": new Uint8Array([0xff, 0xfe, 0x3c, 0]) }, "not UTF-8"],
      [{ "logo.png": new Uint8Array(512 * 1024 + 1) }, "larger than 512 KB"],
      [{ "logo.png": PNG, "logo.svg": DRAWING }, "keep only one of"],
    ];
    for (const [files, reason] of refusals) {
      await rm(folder, { recursive: true });
      folder = await temporaryFolder();
      await put(files);
      expect(await refusal()).toContain(reason);
    }
    await rm(folder, { recursive: true });
    expect(await refusal()).toContain("cannot read the branding folder");
    folder = await temporaryFolder();
  });

  test("may not be SVGs that run code or load anything", async () => {
    const active = [
      "<script>alert(1)</script>",
      '<svg:script href="#a"/>',
      '<path onload="alert(1)"/>',
      "<foreignObject><p/></foreignObject>",
      '<a href="#a" title="javascript:alert(1)"/>',
    ];
    const outside = [
      '<image href="https://tracker.example/a.png"/>',
      "<image xlink:href='//tracker.example/a.png'/>",
      '<use href="/other.svg#a"/>',
      "<style>@import 'https://tracker.example/a.css';</style>",
      '<path fill="url( https://tracker.example/a )"/>',
      `<style>.a{fill:url("https://tracker.example/a")}</style>`,
    ];
    for (const body of active) {
      await put({ "logo.svg": svg(body) });
      expect(await refusal(), body).toContain("active content");
    }
    for (const body of outside) {
      await put({ "logo.svg": svg(body) });
      expect(await refusal(), body).toContain("from outside the file");
    }
    await put({ "logo.svg": svg('<image href="data:image/png;base64,iVBORw0KGgo="/>') });
    expect((await loadBrandAssets(folder)).logo).not.toBeNull();
  });
});

test("the server hands out branding files with a locked-down policy", async () => {
  await put({ "logo.svg": DRAWING });
  const server = await startSelfhostServer({
    PUBLIC_ORIGIN: "https://desk.example",
    AUTH_SECRET: "branding-test-secret-0123456789abcdef",
    SERVER_NAME: "Acme Remote",
    OPENDESK_BRANDING_DIR: folder,
  });
  try {
    const config = (await (await fetch(`${server.baseUrl}/api/config`)).json()) as {
      branding: { logo: string };
    };
    expect(config.branding.logo).toMatch(/^\/branding\/logo\?v=[0-9a-f]{16}$/);
    const picture = await fetch(`${server.baseUrl}${config.branding.logo}`);
    expect(await picture.text()).toBe(DRAWING);
    expect(picture.headers.get("content-type")).toBe("image/svg+xml");
    expect(picture.headers.get("x-content-type-options")).toBe("nosniff");
    expect(picture.headers.get("cache-control")).toContain("immutable");
    const policy = picture.headers.get("content-security-policy") ?? "";
    expect(policy).toContain("default-src 'none'");
    expect(policy).toContain("sandbox");
    const unversioned = await fetch(`${server.baseUrl}/branding/logo`);
    expect(unversioned.headers.get("cache-control")).toBe("no-cache");

    const page = await fetch(server.baseUrl);
    expect(await page.text()).toContain("<title>Acme Remote</title>");
    expect(page.headers.get("content-security-policy")).not.toContain("unsafe");
  } finally {
    await server.stop();
  }
});
