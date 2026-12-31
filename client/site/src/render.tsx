import { renderToStaticMarkup } from "react-dom/server";
import type { SiteConfig } from "../site.config.ts";
import { PageHead } from "./components/page-head.tsx";
import { DownloadPage } from "./pages/download.tsx";
import { Home } from "./pages/home.tsx";
import { NotFound } from "./pages/not-found.tsx";

export type PageName = "home" | "download" | "not-found";
export type RenderedPage = { head: string; body: string };

export function renderPage(page: PageName, site: SiteConfig): RenderedPage {
  const Page = { home: Home, download: DownloadPage, "not-found": NotFound }[page];
  return {
    head: renderToStaticMarkup(<PageHead page={page} site={site} />),
    body: renderToStaticMarkup(<Page site={site} />),
  };
}

export { renderGuide } from "./pages/guide.tsx";
