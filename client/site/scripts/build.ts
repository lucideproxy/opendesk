import { cp, rm } from "node:fs/promises";
import { basename, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build, type Plugin } from "vite";
import { robots, sitemap } from "../prerender/discovery-files.ts";
import { documentation } from "../prerender/guides.ts";
import { preloadFonts } from "../prerender/preload-fonts.ts";
import { fillTemplate, isPageFile, PAGES } from "../prerender/template.ts";
import type * as Render from "../src/render.tsx";
import { readSiteConfig, type SiteConfig } from "../site.config.ts";

type Renderer = typeof Render;

const root = resolve(import.meta.dirname, "..");
const output = resolve(root, "dist");
const serverOutput = resolve(root, "node_modules/.site-server");

async function buildRenderer(): Promise<Renderer> {
  await build({
    root,
    logLevel: "warn",
    ssr: { noExternal: true },
    build: {
      ssr: "src/render.tsx",
      ssrEmitAssets: true,
      outDir: serverOutput,
      emptyOutDir: true,
      copyPublicDir: false,
    },
  });
  return (await import(pathToFileURL(resolve(serverOutput, "render.js")).href)) as Renderer;
}

function prerender({ renderPage }: Renderer, site: SiteConfig): Plugin {
  return {
    name: "opendesk-prerender",
    transformIndexHtml: {
      order: "post",
      handler(html, { filename }) {
        const file = basename(filename);
        if (file === "docs.html") return html;
        if (!isPageFile(file)) throw new Error(`No page is defined for ${file}`);
        return fillTemplate(html, renderPage(PAGES[file], site));
      },
    },
  };
}

const site = readSiteConfig(process.env, true);
const renderer = await buildRenderer();
await build({
  root,
  plugins: [prerender(renderer, site), preloadFonts()],
  build: {
    outDir: output,
    emptyOutDir: true,
    rolldownOptions: {
      input: [...Object.keys(PAGES), "docs.html"].map((file) => resolve(root, file)),
    },
  },
});
await cp(resolve(serverOutput, "site"), resolve(output, "site"), {
  recursive: true,
  filter: (path) => !/\.(css|woff2)$/.test(path),
});
const { pages, files } = documentation(site);
const template = await Bun.file(resolve(output, "docs.html")).text();
await Promise.all([
  rm(resolve(output, "docs.html")),
  ...pages.map((page) =>
    Bun.write(
      resolve(output, "docs", page.slug + ".html"),
      fillTemplate(template, renderer.renderGuide(page, pages, site)),
    ),
  ),
  ...Array.from(files, ([path, contents]) => Bun.write(resolve(output, path.slice(1)), contents)),
  Bun.write(
    resolve(output, "sitemap.xml"),
    sitemap(
      site.origin,
      pages.map((page) => page.url),
    ),
  ),
  Bun.write(resolve(output, "robots.txt"), robots(site.origin)),
  rm(serverOutput, { recursive: true }),
]);
