import { afterAll, expect, test } from "bun:test";
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { Window } from "happy-dom";
import { sitemap } from "../prerender/discovery-files.ts";
import { documentation } from "../prerender/guides.ts";
import { readSiteConfig } from "../site.config.ts";
import { findSections } from "../src/docs/search.ts";
import { renderGuide, renderPage } from "../src/render.tsx";

const repository = resolve(import.meta.dirname, "../../..");
const site = readSiteConfig({ OPENDESK_SITE_DOMAIN: "docs.example.org" }, true);
const window = new Window({
  url: site.origin,
});
const { pages, files } = documentation(site);
const rendered = pages.map((page) => ({ ...renderGuide(page, pages, site), url: page.url }));
const home = { ...renderPage("home", site), url: "/" };
afterAll(() => window.happyDOM.close());

test("the homepage and guides link to existing files, pages and sections", () => {
  const targets = new Map<string, Set<string>>();
  const links: URL[] = [];
  for (const { url, body } of [
    home,
    { ...renderPage("download", site), url: "/download" },
    ...rendered,
  ]) {
    window.document.body.innerHTML = body;
    const ids = Array.from(window.document.querySelectorAll("[id]"), (el) => el.id);
    expect(new Set(ids).size).toBe(ids.length);
    targets.set(url, new Set(ids));
    for (const a of window.document.querySelectorAll("a[href]")) {
      links.push(new URL(a.getAttribute("href") ?? "", site.origin + url));
    }
  }
  expect(links.map((url) => url.pathname + url.hash)).toContain("/docs/setup#hosted-on-cloudflare");
  const paths = new Set<string>();
  for (const url of links) {
    for (const kind of ["blob", "tree", "edit"]) {
      const prefix = site.githubUrl + "/" + kind + "/main/";
      if (url.href.startsWith(prefix)) paths.add(url.href.slice(prefix.length).split("#")[0] ?? "");
    }
    if (url.origin !== site.origin || url.href === site.dashboardUrl || files.has(url.pathname))
      continue;
    expect(targets.has(url.pathname), url.href).toBe(true);
    if (url.hash)
      expect(targets.get(url.pathname)?.has(decodeURIComponent(url.hash.slice(1))), url.href).toBe(
        true,
      );
  }
  expect(paths.size).toBeGreaterThan(pages.length);
  for (const path of paths) expect(existsSync(resolve(repository, path)), path).toBe(true);
});

test("every page works without scripts and has a matching Markdown export", () => {
  const map = sitemap(
    site.origin,
    pages.map((page) => page.url),
  );
  const index = files.get("/llms.txt");
  const full = files.get("/llms-full.txt");
  expect(pages.length).toBeGreaterThan(12);
  for (const page of pages) {
    const { head, body } = renderGuide(page, pages, site);
    window.document.head.innerHTML = head;
    window.document.body.innerHTML = body;
    const doc = window.document;
    expect(doc.querySelectorAll("h1")).toHaveLength(1);
    expect(doc.querySelector("h1")?.textContent).toBe(page.title);
    expect(doc.querySelector("link[rel=canonical]")?.getAttribute("href")).toBe(
      site.origin + page.url,
    );
    expect(doc.querySelector("link[type='text/markdown']")?.getAttribute("href")).toBe(
      site.origin + page.raw,
    );
    expect(doc.querySelector("style,script,[style]")).toBeNull();
    expect(doc.querySelectorAll(".sidebar a[aria-current=page]")).toHaveLength(1);
    expect(doc.querySelector(".sidebar a[aria-current=page]")?.getAttribute("href")).toBe(page.url);
    expect(page.html.length).toBeGreaterThan(250);
    expect(map).toContain(site.origin + page.url + "</loc>");
    expect(files.get(page.raw)).toBe(page.markdown);
    expect(index).toContain("(" + site.origin + page.raw + ")");
    expect(full).toContain(page.markdown.trim());
    expect(page.markdown).not.toMatch(/\]\((?:\.\.?\/|#|\/)/);
  }
  expect(
    files.get("/docs/agents.md")?.match(/Read https:\/\/docs.example.org\/docs\/agents.md/g),
  ).toHaveLength(4);
  expect(files.get("/docs/agents.md")).toContain(
    site.origin + "/docs/integration-quickstart.md#link-to-the-dashboard",
  );
  expect(files.get("/docs/index.md")).toContain(site.origin + "/llms.txt");
});

test("search ranks titles first and can find code, table text and links to headings", () => {
  const entries = pages.flatMap((p) => p.search);
  expect(JSON.parse(files.get("/docs/search.json") ?? "")).toEqual(entries);
  expect(findSections(entries, "")).toHaveLength(pages.length);
  expect(findSections(entries, " INTEGRATION quickstart ")[0]?.url).toBe(
    "/docs/integration-quickstart",
  );
  expect(findSections(entries, "openFirstComputer")[0]?.url).toBe(
    "/docs/integration-quickstart#build-your-own-viewer-for-opendesk-accounts",
  );
  expect(
    findSections(entries, "paying owner").some(
      (hit) => hit.url === "/docs/agents#verify-before-you-finish",
    ),
  ).toBe(true);
  expect(findSections(entries, "intentionally-missing")).toHaveLength(0);
  for (const entry of entries) {
    const [path, id] = entry.url.split("#");
    const page = pages.find((p) => p.url === path);
    expect(page).toBeDefined();
    if (id) expect(page?.headings.some((h) => h.id === id)).toBe(true);
  }
});
