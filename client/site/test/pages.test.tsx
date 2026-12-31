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

describe.each(["home", "download", "not-found"] as const)("%s page", (page) => {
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

test("the preview links to versioned installers and explains where to sign in", () => {
  const link = open("home").querySelector(".hero a");
  expect(link?.getAttribute("href")).toBe("/download");
  const page = open("download");
  expect(page.querySelector("link[rel=canonical]")?.getAttribute("href")).toBe(
    site.origin + "/download",
  );
  const base = site.githubUrl + "/releases/download/v0.1.2/";
  expect(page.querySelector(`a[href="${base}SHA256SUMS"]`)).not.toBeNull();
  expect(page.querySelector("#mac")?.textContent).toContain("Developer ID");
  expect(page.querySelector("#mac")?.textContent).toContain("Copy to Applications");
  expect(page.querySelector("#windows")?.textContent).toContain("unsigned");
  expect(page.body.textContent).toContain("create an account");
  expect(page.querySelector("a[href='/docs/self-hosting']")).not.toBeNull();
});

test("each download target offers the right package without scripts or expanding help", () => {
  const page = open("download");
  expect(page.querySelector('nav a[aria-current="page"]')?.getAttribute("href")).toBe("/download");
  const base = site.githubUrl + "/releases/download/v0.1.2/";
  for (const [id, label, file] of [
    ["windows", "Windows installer", "OpenDesk-0.1.2-windows-setup.exe"],
    ["mac", "Apple silicon", "OpenDesk-0.1.2-arm64-unsigned.dmg"],
    ["mac", "Intel", "OpenDesk-0.1.2-amd64-unsigned.dmg"],
    ["linux", "x64", "opendesk-host-0.1.2-linux-amd64.tar.gz"],
    ["linux", "ARM64", "opendesk-host-0.1.2-linux-arm64.tar.gz"],
    ["server", "Server ZIP", "opendesk-server-0.1.2.zip"],
  ] as const) {
    const link = page.querySelector(`#${id} a[href="${base}${file}"]`);
    expect(link?.textContent.trim()).toBe(label);
    expect(link?.getAttribute("aria-label")).toContain(label);
    expect(link?.closest("details")).toBeNull();
  }
});

test("the connection guide uses the configured dashboard", () => {
  const dashboardUrl = "https://mydesk.example/machines";
  window.document.body.innerHTML = renderPage("download", { ...site, dashboardUrl }).body;
  const guide = window.document.querySelector("main details");
  expect(guide?.textContent).toContain("https://mydesk.example");
  expect(guide?.querySelector("a")?.getAttribute("href")).toBe(dashboardUrl);
});
