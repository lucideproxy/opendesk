import { Hono } from "hono";
import { ApiFailure } from "../failure.ts";

export type BrandAsset = { type: string; bytes: Uint8Array<ArrayBuffer>; version: string };
export type BrandAssets = { logo: BrandAsset | null; favicon: BrandAsset | null };

export const BRANDING_PATH = "/branding";
export const NO_BRAND_ASSETS: BrandAssets = { logo: null, favicon: null };

export function brandAssetUrl(name: keyof BrandAssets, assets: BrandAssets): string | null {
  const asset = assets[name];
  return asset && `${BRANDING_PATH}/${name}?v=${asset.version}`;
}

export function brandingRoutes({ logo, favicon }: BrandAssets) {
  const assets = new Map(Object.entries({ logo, favicon }));
  return new Hono().get("/:name", (context) => {
    const asset = assets.get(context.req.param("name"));
    if (!asset) throw new ApiFailure("not-found", "no such picture");
    const current = context.req.query("v") === asset.version;
    return context.body(asset.bytes, 200, {
      "content-type": asset.type,
      "cache-control": current ? "public, max-age=31536000, immutable" : "no-cache",
    });
  });
}
