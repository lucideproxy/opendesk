import { readdir } from "node:fs/promises";
import { extname, join, parse } from "node:path";
import type { BrandAsset, BrandAssets } from "@opendesk/server";
import { requireInertSvg } from "./inert-svg.ts";

const MAX_BYTES = 512 * 1024;

type Picture = { type: string; check: (bytes: Uint8Array) => void };

function startsWith(offset: number, ...signature: number[]) {
  return (bytes: Uint8Array) => {
    if (!signature.every((byte, index) => bytes[offset + index] === byte)) {
      throw new Error("the contents don't match the file type");
    }
  };
}

const PNG: Picture = { type: "image/png", check: startsWith(0, 0x89, 0x50, 0x4e, 0x47) };
const WEBP: Picture = { type: "image/webp", check: startsWith(8, 0x57, 0x45, 0x42, 0x50) };
const ICO: Picture = { type: "image/x-icon", check: startsWith(0, 0, 0, 1, 0) };
const SVG: Picture = { type: "image/svg+xml", check: requireInertSvg };

const LOGO_FORMATS = new Map([
  [".svg", SVG],
  [".png", PNG],
  [".webp", WEBP],
]);
const FAVICON_FORMATS = new Map([
  [".svg", SVG],
  [".png", PNG],
  [".ico", ICO],
]);

async function readPicture(path: string, { type, check }: Picture): Promise<BrandAsset> {
  const file = Bun.file(path);
  if (file.size > MAX_BYTES) throw new Error(`it is larger than ${MAX_BYTES / 1024} KB`);
  const bytes = new Uint8Array(await file.arrayBuffer());
  check(bytes);
  const version = new Bun.CryptoHasher("sha256").update(bytes).digest("hex").slice(0, 16);
  return { type, bytes, version };
}

export async function loadBrandAssets(folder: string | null): Promise<BrandAssets> {
  if (folder === null) return { logo: null, favicon: null };
  const names = await readdir(folder).catch((error: unknown) => {
    throw new Error(`cannot read the branding folder ${folder}`, { cause: error });
  });

  async function load(name: string, formats: Map<string, Picture>): Promise<BrandAsset | null> {
    const [found, another] = names.filter((file) => parse(file).name.toLowerCase() === name);
    if (found === undefined) return null;
    if (another !== undefined) {
      throw new Error(`keep only one of ${found} and ${another} in the branding folder`);
    }
    const picture = formats.get(extname(found).toLowerCase());
    if (!picture) {
      throw new Error(`branding file ${found} must end in ${[...formats.keys()].join(", ")}`);
    }
    return readPicture(join(folder ?? "", found), picture).catch((error: unknown) => {
      throw new Error(`cannot use branding file ${found}`, { cause: error });
    });
  }

  const logo = await load("logo", LOGO_FORMATS);
  const favicon = await load("favicon", FAVICON_FORMATS);
  return { logo, favicon: favicon ?? logo };
}
