import { basename } from "node:path";
import type { Plugin, ViteDevServer } from "vite";
import type * as Render from "../src/render.tsx";
import { readSiteConfig } from "../site.config.ts";
import { fillTemplate, isPageFile, PAGES } from "./template.ts";

type Renderer = typeof Render;

export function devPages(): Plugin {
  let server: ViteDevServer | undefined;
  return {
    name: "dididesk-dev-pages",
    apply: "serve",
    configureServer(created) {
      server = created;
    },
    async transformIndexHtml(html, { filename }) {
      const file = basename(filename);
      if (!server || !isPageFile(file)) return html;
      const { renderPage } = (await server.ssrLoadModule("/src/render.tsx")) as Renderer;
      return fillTemplate(html, renderPage(PAGES[file], readSiteConfig(process.env, false)));
    },
  };
}
