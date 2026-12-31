import { readFile } from "node:fs/promises";
import { basename, resolve } from "node:path";
import { documentation } from "./guides.ts";
import type { Plugin, ViteDevServer } from "vite";
import type * as Render from "../src/render.tsx";
import { readSiteConfig } from "../site.config.ts";
import { fillTemplate, isPageFile, PAGES } from "./template.ts";

type Renderer = typeof Render;

export function devPages(): Plugin {
  let server: ViteDevServer | undefined;
  return {
    name: "opendesk-dev-pages",
    apply: "serve",
    configureServer(created) {
      server = created;
      created.middlewares.use((request, response, next) => {
        const path = request.url?.split("?")[0] ?? "/";
        if (
          path !== "/docs" &&
          !path.startsWith("/docs/") &&
          !["/llms.txt", "/llms-full.txt"].includes(path)
        ) {
          next();
          return;
        }
        async function serveGuide() {
          const site = readSiteConfig(process.env, false);
          const { pages, files } = documentation(site);
          const content = files.get(path);
          if (content !== undefined) {
            const type = path.endsWith(".json")
              ? "application/json"
              : path.endsWith(".md")
                ? "text/markdown"
                : "text/plain";
            response.setHeader("Content-Type", type + "; charset=utf-8");
            return response.end(content);
          }
          const page = pages.find(
            (item) => item.url.replace(/\/$/, "") === path.replace(/\/$/, ""),
          );
          if (!page) {
            response.statusCode = 404;
            return response.end("Guide not found");
          }
          const { renderGuide } = (await created.ssrLoadModule("/src/render.tsx")) as Renderer;
          const template = await readFile(resolve(created.config.root, "docs.html"), "utf8");
          const shell = await created.transformIndexHtml("/docs.html", template);
          response.setHeader("Content-Type", "text/html; charset=utf-8");
          response.end(fillTemplate(shell, renderGuide(page, pages, site)));
        }
        void serveGuide().catch(next);
      });
    },
    async transformIndexHtml(html, { filename }) {
      const file = basename(filename);
      if (!server || !isPageFile(file)) return html;
      const { renderPage } = (await server.ssrLoadModule("/src/render.tsx")) as Renderer;
      return fillTemplate(html, renderPage(PAGES[file], readSiteConfig(process.env, false)));
    },
  };
}
