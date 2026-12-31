import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { Window } from "happy-dom";
import { readSiteConfig } from "../site.config.ts";
import { type PageName, renderPage } from "../src/render.tsx";

const site = readSiteConfig({ OPENDESK_SITE_DOMAIN: "desk.dev" }, true);
let window: Window;

beforeEach(() => {
  window = new Window();
});
afterEach(() => window.happyDOM.close());

function open(page: PageName) {
  const { head, body } = renderPage(page, site);
  window.document.head.innerHTML = head;
  window.document.body.innerHTML = body;
  return window.document;
}

describe.each(["home", "not-found"] as const)("%s page", (page) => {
  test("works under a policy without inline styles or scripts", () => {
    const { head, body } = renderPage(page, site);
    expect(`${head}${body}`).not.toMatch(/\sstyle=|<style|<script|\son[a-z]+=/);
  });

  test("loads nothing from another origin", () => {
    const sources = [...open(page).querySelectorAll("[src], [srcset]")];
    expect(sources.length).toBeGreaterThan(0);
    for (const element of sources) {
      const source = element.getAttribute("src") ?? element.getAttribute("srcset") ?? "";
      expect(source).not.toMatch(/^(https?:)?\/\//);
    }
  });

  test("has one main heading and no repeated ids", () => {
    const document = open(page);
    const ids = [...document.querySelectorAll("[id]")].map(({ id }) => id);
    expect(document.querySelectorAll("h1")).toHaveLength(1);
    expect(new Set(ids).size).toBe(ids.length);
  });
});

describe("home page", () => {
  test("every link inside the page has a target", () => {
    const document = open("home");
    const targets = [...document.querySelectorAll("a[href^='#'], a[href^='/#']")].map(
      (link) => link.getAttribute("href")?.split("#")[1] ?? "",
    );
    expect(targets.length).toBeGreaterThan(2);
    for (const target of targets) expect(document.getElementById(target)).not.toBeNull();
  });

  test("describes itself to search engines and link previews with absolute addresses", () => {
    const document = open("home");
    const content = (selector: string) => document.querySelector(selector)?.getAttribute("content");
    expect(document.querySelector("link[rel=canonical]")?.getAttribute("href")).toBe(
      "https://desk.dev/",
    );
    const image = content("meta[property='og:image']");
    expect(image).toBe("https://desk.dev/og.png?v=desktop");
    expect(content("meta[name='twitter:image']")).toBe(image);
    expect(content("meta[property='og:image:alt']")).toContain(
      document.querySelector("h1")?.textContent ?? "missing headline",
    );
    expect(content("meta[name=description]")?.length).toBeLessThan(165);
  });

  test("says what its pictures of the product show", () => {
    const described = [...open("home").querySelectorAll("img")].map(({ alt }) => alt);
    expect(described.filter(Boolean)).toHaveLength(2);
  });

  test("shows the interactive parts before any script runs", () => {
    const islands = [...open("home").querySelectorAll("[data-island]")];
    expect(islands.length).toBeGreaterThan(2);
    for (const island of islands) expect(island.children.length).toBeGreaterThan(0);
  });
});

test("the missing page stays out of search results", () => {
  expect(renderPage("not-found", site).head).toContain('content="noindex"');
});
